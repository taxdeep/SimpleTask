package ops

// Usage is how much of something is taken, in bytes.
type Usage struct {
	Used  uint64 `json:"used"`
	Total uint64 `json:"total"`
}

// Host is the machine the server runs on. A nil part could not be read, as on
// a system without /proc.
type Host struct {
	Name   string     `json:"name"`
	OS     string     `json:"os"`
	Cores  int        `json:"cores"`
	CPU    *float64   `json:"cpu"`  // percent busy, all cores together
	Load   *[3]string `json:"load"` // 1, 5 and 15 minutes
	Memory *Usage     `json:"memory"`
	Swap   *Usage     `json:"swap"`
	Disk   *Usage     `json:"disk"`   // where backups go
	Uptime int64      `json:"uptime"` // seconds; 0 = unknown
	// AppMemory is what this program takes.
	AppMemory uint64 `json:"app_memory"`
}
