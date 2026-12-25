package intake

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"

	"citus/core/attachments"
	"citus/core/platform"
)

// Server serves the module. Reads are open to every member, changes need an
// accountant (core/http guard).
type Server struct {
	svc *Service
	db  *platform.DB
}

// NewServer constructs the server.
func NewServer(svc *Service, db *platform.DB) *Server { return &Server{svc: svc, db: db} }

// Register mounts the routes under /api/c/{companyID}/intake.
func (s *Server) Register(r chi.Router) {
	svc := s.svc
	id := func(req *http.Request) string { return chi.URLParam(req, "id") }
	r.Route("/api/c/{companyID}/intake", func(r chi.Router) {
		r.Get("/overview", s.tx(func(req *http.Request, tx platform.Tx) (any, error) { return svc.Overview(req.Context(), tx) }))

		// What is remembered about merchants.
		r.Get("/merchants", s.tx(func(req *http.Request, tx platform.Tx) (any, error) { return svc.Memory(req.Context(), tx) }))
		r.Put("/merchants", withBody(s, func(req *http.Request, tx platform.Tx, in RuleInput) (any, error) {
			return svc.SaveRule(req.Context(), tx, in)
		}))
		r.Delete("/merchants", s.tx(func(req *http.Request, tx platform.Tx) (any, error) {
			q := req.URL.Query()
			return svc.DeleteRule(req.Context(), tx, q.Get("merchant"), q.Get("direction"))
		}))
		r.Post("/merchants/merge", withBody(s, func(req *http.Request, tx platform.Tx, in struct {
			From string `json:"from"`
			Into string `json:"into"`
		}) (any, error) {
			return svc.Merge(req.Context(), tx, in.From, in.Into)
		}))
		r.Delete("/merchants/names", s.tx(func(req *http.Request, tx platform.Tx) (any, error) {
			return svc.SplitName(req.Context(), tx, req.URL.Query().Get("alias"))
		}))
		r.Get("/merchants/booked", s.tx(func(req *http.Request, tx platform.Tx) (any, error) { return svc.Candidates(req.Context(), tx) }))
		r.Post("/merchants/booked", withBody(s, func(req *http.Request, tx platform.Tx, in struct {
			Rules []RuleInput `json:"rules"`
		}) (any, error) {
			added, m, err := svc.Adopt(req.Context(), tx, in.Rules)
			return map[string]any{"added": added, "memory": m}, err
		}))

		r.Get("/documents", s.tx(func(req *http.Request, tx platform.Tx) (any, error) { return svc.List(req.Context(), tx) }))
		r.Post("/documents", s.plain(s.upload))
		r.Get("/documents/{id}", s.tx(func(req *http.Request, tx platform.Tx) (any, error) { return svc.Get(req.Context(), tx, id(req)) }))
		r.Get("/documents/{id}/file", s.file)
		r.Delete("/documents/{id}", s.discard)
		r.Post("/documents/{id}/refresh", s.tx(func(req *http.Request, tx platform.Tx) (any, error) { return svc.Refresh(req.Context(), tx, id(req)) }))
		r.Put("/documents/{id}", s.header)
		r.Put("/documents/{id}/layout", s.plain(func(req *http.Request, c platform.CompanyID) (any, error) {
			var l Layout
			if err := body(req, &l); err != nil {
				return nil, err
			}
			return s.again(req, c, func(tx platform.Tx) error { return svc.SetLayout(req.Context(), tx, id(req), l) })
		}))
		r.Post("/documents/{id}/retry", s.plain(func(req *http.Request, c platform.CompanyID) (any, error) {
			kind := req.URL.Query().Get("kind")
			return s.again(req, c, func(tx platform.Tx) error { return svc.Retry(req.Context(), tx, id(req), kind) })
		}))
		// A bill is approved and posted as a whole, and taken back as a whole.
		r.Post("/documents/{id}/bill", s.plain(func(req *http.Request, c platform.CompanyID) (any, error) {
			var in Decision
			if err := body(req, &in); err != nil {
				return nil, err
			}
			return svc.PostBill(req.Context(), c, id(req), in)
		}))
		r.Delete("/documents/{id}/bill", s.tx(func(req *http.Request, tx platform.Tx) (any, error) { return svc.UndoBill(req.Context(), tx, id(req)) }))
		r.Post("/documents/{id}/lines", withBody(s, func(req *http.Request, tx platform.Tx, e Edit) (any, error) {
			return svc.AddLine(req.Context(), tx, id(req), e)
		}))
		r.Post("/documents/{id}/ticks", withBody(s, func(req *http.Request, tx platform.Tx, in struct {
			Lines  []string `json:"line_ids"`
			Ticked bool     `json:"ticked"`
		}) (any, error) {
			return map[string]bool{"ok": true}, svc.Tick(req.Context(), tx, id(req), in.Lines, in.Ticked)
		}))
		for _, x := range []struct {
			path string
			do   func(req *http.Request, c platform.CompanyID, ids []string) (Outcome, error)
		}{
			{"post", func(req *http.Request, c platform.CompanyID, ids []string) (Outcome, error) {
				return svc.Post(req.Context(), c, id(req), ids)
			}},
			{"undo", func(req *http.Request, c platform.CompanyID, ids []string) (Outcome, error) {
				return svc.Undo(req.Context(), c, id(req), ids)
			}},
		} {
			r.Post("/documents/{id}/"+x.path, s.plain(func(req *http.Request, c platform.CompanyID) (any, error) {
				var in struct {
					Lines []string `json:"line_ids"`
				}
				if err := body(req, &in); err != nil {
					return nil, err
				}
				return x.do(req, c, in.Lines)
			}))
		}
		r.Patch("/lines/{id}", withBody(s, func(req *http.Request, tx platform.Tx, e Edit) (any, error) {
			return svc.EditLine(req.Context(), tx, id(req), e)
		}))
		r.Delete("/lines/{id}", s.tx(func(req *http.Request, tx platform.Tx) (any, error) {
			return svc.DeleteLine(req.Context(), tx, id(req))
		}))
		r.Get("/lines/{id}/choices", s.tx(func(req *http.Request, tx platform.Tx) (any, error) { return svc.Choices(req.Context(), tx, id(req)) }))
		r.Get("/entries/{id}/sources", s.tx(func(req *http.Request, tx platform.Tx) (any, error) { return svc.Sources(req.Context(), tx, id(req)) }))
	})
}

func companyOf(req *http.Request) platform.CompanyID {
	return platform.CompanyID(chi.URLParam(req, "companyID"))
}

func body(req *http.Request, v any) error {
	if err := json.NewDecoder(io.LimitReader(req.Body, 1<<20)).Decode(v); err != nil {
		return refuse("bad_request", "the request cannot be read")
	}
	return nil
}

func (s *Server) write(w http.ResponseWriter, out any, err error) {
	status := http.StatusOK
	if err != nil {
		code, msg := s.svc.refusal(err, "failed")
		out = map[string]string{"code": code, "message": msg}
		switch code {
		case "intake.not_found":
			status = http.StatusNotFound
		case "intake.bad_request":
			status = http.StatusBadRequest
		case "intake.busy":
			status = http.StatusConflict
		case "intake.failed":
			status = http.StatusInternalServerError
		default:
			status = http.StatusUnprocessableEntity
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(out)
}

// tx runs fn in a company transaction.
func (s *Server) tx(fn func(*http.Request, platform.Tx) (any, error)) http.HandlerFunc {
	return s.plain(func(req *http.Request, c platform.CompanyID) (out any, err error) {
		err = s.db.InTx(req.Context(), c, func(tx platform.Tx) (err error) {
			out, err = fn(req, tx)
			return err
		})
		return out, err
	})
}

// withBody is tx for a request with a JSON body, read once however often the
// transaction is tried.
func withBody[T any](s *Server, fn func(*http.Request, platform.Tx, T) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		var in T
		if err := body(req, &in); err != nil {
			s.write(w, nil, err)
			return
		}
		s.tx(func(req *http.Request, tx platform.Tx) (any, error) { return fn(req, tx, in) })(w, req)
	}
}

// plain runs fn, which opens its own transactions.
func (s *Server) plain(fn func(*http.Request, platform.CompanyID) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		out, err := fn(req, companyOf(req))
		s.write(w, out, err)
	}
}

// again runs a change after which the document is read again.
func (s *Server) again(req *http.Request, c platform.CompanyID, fn platform.TxFunc) (any, error) {
	if err := s.db.InTx(req.Context(), c, fn); err != nil {
		return nil, err
	}
	s.svc.enqueue(c, chi.URLParam(req, "id"))
	return map[string]bool{"ok": true}, nil
}

func (s *Server) header(w http.ResponseWriter, req *http.Request) {
	var h Header
	if err := body(req, &h); err != nil {
		s.write(w, nil, err)
		return
	}
	c, doc := companyOf(req), chi.URLParam(req, "id")
	var out Review
	again := false
	err := s.db.InTx(req.Context(), c, func(tx platform.Tx) (err error) {
		out, again, err = s.svc.SetHeader(req.Context(), tx, doc, h)
		return err
	})
	if err == nil && again {
		s.svc.enqueue(c, doc)
	}
	s.write(w, out, err)
}

func (s *Server) upload(req *http.Request, c platform.CompanyID) (any, error) {
	req.Body = http.MaxBytesReader(nil, req.Body, attachments.MaxSize+1<<20)
	mr, err := req.MultipartReader()
	if err != nil {
		return nil, refuse("bad_request", "a file is expected")
	}
	account, kind := "", ""
	for {
		p, err := mr.NextPart()
		if err != nil {
			var big *http.MaxBytesError
			if errors.As(err, &big) {
				return nil, attachments.ErrTooLarge
			}
			return nil, refuse("bad_request", "a file is expected")
		}
		switch p.FormName() {
		case "account_id":
			b, err := io.ReadAll(io.LimitReader(p, 64))
			if err != nil || len(b) > 0 && !isUUID(string(b)) {
				return nil, refuse("bad_account", "bank account not found")
			}
			account = string(b)
		case "kind":
			b, err := io.ReadAll(io.LimitReader(p, 16))
			if err != nil {
				return nil, refuse("bad_request", "a file is expected")
			}
			kind = string(b)
		case "file": // comes last
			b, err := io.ReadAll(io.LimitReader(p, attachments.MaxSize+1))
			if err != nil || len(b) > attachments.MaxSize {
				return nil, attachments.ErrTooLarge
			}
			id, err := s.svc.Upload(req.Context(), c, kind, p.FileName(), b, account)
			return map[string]string{"id": id}, err
		}
	}
}

func (s *Server) discard(w http.ResponseWriter, req *http.Request) {
	var key string
	err := s.db.InTx(req.Context(), companyOf(req), func(tx platform.Tx) (err error) {
		key, err = s.svc.Discard(req.Context(), tx, chi.URLParam(req, "id"))
		return err
	})
	if err == nil {
		if err := s.svc.files.Remove(key); err != nil {
			log.Printf("intake: discarded file: %v", err)
		}
	}
	s.write(w, map[string]bool{"ok": err == nil}, err)
}

// file serves the original. Its type was told from its content; the browser
// must not guess another, and nothing in it may run.
func (s *Server) file(w http.ResponseWriter, req *http.Request) {
	var d Document
	err := s.db.InTx(req.Context(), companyOf(req), func(tx platform.Tx) (err error) {
		d, err = getDoc(req.Context(), tx, chi.URLParam(req, "id"), false)
		return err
	})
	var b []byte
	if err == nil {
		b, err = s.svc.files.Read(d.key)
	}
	if err != nil {
		s.write(w, nil, err)
		return
	}
	how, typ := "inline", d.MimeType
	if strings.HasPrefix(typ, "text/") {
		how, typ = "attachment", "text/plain; charset=utf-8"
		b = []byte(decodeText(b))
	} else if typ != "application/pdf" {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	}
	if req.URL.Query().Get("download") != "" {
		how = "attachment"
	}
	h := w.Header()
	h.Set("Content-Type", typ)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "private, no-store")
	h.Set("Content-Disposition", mime.FormatMediaType(how, map[string]string{"filename": d.FileName}))
	if h.Get("Content-Disposition") == "" {
		h.Set("Content-Disposition", how+"; filename*=UTF-8''"+url.PathEscape(d.FileName))
	}
	_, _ = w.Write(b)
}
