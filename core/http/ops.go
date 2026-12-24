package http

import (
	"context"
	"errors"
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"

	"citus/core/ops"
)

// UseOps adds the server status and database backups, for system
// administrators. A backup holds every company's books, so nobody else may
// come near one, and each download and deletion is logged.
func (s *Server) UseOps(r chi.Router, svc *ops.Service) {
	r.Get("/api/admin/status", func(w http.ResponseWriter, req *http.Request) {
		if _, ok := s.requireSysadmin(w, req); !ok {
			return
		}
		st, err := svc.Status(req.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "internal", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, st)
	})
	list := func(w http.ResponseWriter) {
		b, err := svc.ListBackups()
		if err != nil {
			writeOpsErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, b)
	}
	r.Get("/api/admin/backups", func(w http.ResponseWriter, req *http.Request) {
		if _, ok := s.requireSysadmin(w, req); ok {
			list(w)
		}
	})
	r.Post("/api/admin/backups", func(w http.ResponseWriter, req *http.Request) {
		uid, ok := s.requireSysadmin(w, req)
		if !ok {
			return
		}
		// Leaving the page does not stop a backup.
		b, err := svc.CreateBackup(context.WithoutCancel(req.Context()))
		if err != nil {
			log.Printf("backup by user %s: %v", uid, err)
			writeOpsErr(w, err)
			return
		}
		log.Printf("backup by user %s: %s (%d bytes)", uid, b.Name, b.Size)
		list(w)
	})
	r.Get("/api/admin/backups/files.tar", func(w http.ResponseWriter, req *http.Request) {
		uid, ok := s.requireSysadmin(w, req)
		if !ok {
			return
		}
		log.Printf("copies of uploaded files downloaded by user %s", uid)
		w.Header().Set("Content-Type", "application/x-tar")
		w.Header().Set("Content-Disposition", `attachment; filename="citus-files.tar"`)
		w.Header().Set("Cache-Control", "no-store")
		if err := svc.WriteFiles(req.Context(), w); err != nil {
			log.Printf("copies of uploaded files: %v", err)
			panic(http.ErrAbortHandler) // a cut off download must not look complete
		}
	})
	r.Get("/api/admin/backups/{name}", func(w http.ResponseWriter, req *http.Request) {
		uid, ok := s.requireSysadmin(w, req)
		if !ok {
			return
		}
		name := chi.URLParam(req, "name")
		f, err := svc.OpenBackup(name)
		if err != nil {
			writeOpsErr(w, err)
			return
		}
		defer func() { _ = f.Close() }()
		fi, err := f.Stat()
		if err != nil {
			writeOpsErr(w, err)
			return
		}
		log.Printf("backup %s downloaded by user %s", name, uid)
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, req, name, fi.ModTime(), f)
	})
	r.Delete("/api/admin/backups/{name}", func(w http.ResponseWriter, req *http.Request) {
		uid, ok := s.requireSysadmin(w, req)
		if !ok {
			return
		}
		name := chi.URLParam(req, "name")
		if err := svc.DeleteBackup(name); err != nil {
			writeOpsErr(w, err)
			return
		}
		log.Printf("backup %s deleted by user %s", name, uid)
		list(w)
	})
}

func writeOpsErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ops.ErrBackupOff):
		writeErr(w, http.StatusConflict, "backup.off", err.Error())
	case errors.Is(err, ops.ErrBackupRunning):
		writeErr(w, http.StatusConflict, "backup.running", err.Error())
	case errors.Is(err, ops.ErrBackupSpace):
		writeErr(w, http.StatusConflict, "backup.no_space", err.Error())
	case errors.Is(err, ops.ErrNoBackup):
		writeErr(w, http.StatusNotFound, "backup.not_found", err.Error())
	default:
		writeErr(w, http.StatusInternalServerError, "backup.failed", err.Error())
	}
}
