package ops

import (
	"slices"
	"testing"
	"time"
)

func TestProc(t *testing.T) {
	idle0, all0, ok0 := cpuTimes("cpu  100 5 50 800 20 0 5 20 40 0\ncpu0 1 1 1 1 1 1 1 1 0 0\n")
	idle1, all1, ok1 := cpuTimes("cpu  160 5 70 900 30 0 5 30 90 0\n")
	if !ok0 || !ok1 || idle0 != 820 || all0 != 1000 || idle1-idle0 != 110 || all1-all0 != 200 {
		t.Errorf("cpu: %d/%d %v, %d/%d %v", idle0, all0, ok0, idle1, all1, ok1)
	}
	for _, bad := range []string{"", "intr 1 2 3 4 5 6", "cpu a b c d e f"} {
		if _, _, ok := cpuTimes(bad); ok {
			t.Errorf("%q read as cpu times", bad)
		}
	}
	ram, swap := memory("MemTotal:  4000 kB\nMemFree: 100 kB\nMemAvailable:   3000 kB\nSwapTotal: 0 kB\nSwapFree: 0 kB\nHugePages_Total: 0\n")
	if ram == nil || *ram != (Usage{Used: 1000 * 1024, Total: 4000 * 1024}) || swap != nil {
		t.Errorf("memory %v, swap %v", ram, swap)
	}
	if ram, _ := memory(""); ram != nil {
		t.Errorf("memory out of nothing: %v", ram)
	}
}

func TestAutoBackupDue(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	now := at("2026-12-22 09:00")
	recent, old := now.Add(-20*time.Minute), now.Add(-2*time.Hour)
	for name, c := range map[string]struct {
		now  time.Time
		list Backups
		want bool
	}{
		"none yet":            {now, Backups{}, true},
		"too early":           {at("2026-12-22 01:59"), Backups{}, false},
		"done today":          {now, Backups{Files: []Backup{{Kind: kindAuto, At: at("2026-12-22 02:03")}}}, false},
		"done yesterday":      {now, Backups{Files: []Backup{{Kind: kindAuto, At: at("2026-12-21 23:00")}}}, true},
		"only one by hand":    {now, Backups{Files: []Backup{{Kind: kindManual, At: at("2026-12-22 08:00")}}}, true},
		"failed a moment ago": {now, Backups{ErrorAt: &recent}, false},
		"failed a while ago":  {now, Backups{ErrorAt: &old}, true},
	} {
		if got := autoDue(c.list, c.now); got != c.want {
			t.Errorf("%s: due = %v", name, got)
		}
	}
}

func TestExpired(t *testing.T) {
	var files []Backup
	for i := range AutoKeep + 2 {
		files = append(files, Backup{Name: string(rune('a' + i)), Kind: kindAuto}, Backup{Name: "by hand", Kind: kindManual})
	}
	if got := expired(files); !slices.Equal(got, []string{"o", "p"}) {
		t.Errorf("expired %v", got)
	}
}
