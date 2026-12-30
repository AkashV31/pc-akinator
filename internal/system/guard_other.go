//go:build !windows && !darwin

package system

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

func Harden() {}

func SystemDirs() []string {
	return []string{"/usr", "/bin", "/sbin", "/lib", "/lib32", "/lib64", "/etc", "/boot", "/dev", "/proc", "/sys", "/run"}
}

func socketOwner(port int) (uid string, found bool) {
	want := fmt.Sprintf(":%04X", port)
	for _, name := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		f, err := os.Open(name)
		if err != nil {
			continue
		}
		defer f.Close()
		for sc := bufio.NewScanner(f); sc.Scan(); {
			// sl local_address rem_address st tx:rx tr:tm retrnsmt uid ...
			if x := strings.Fields(sc.Text()); len(x) > 7 && strings.HasSuffix(x[1], want) && strings.Contains(x[1], "0100007F:") {
				return x[7], true
			}
		}
	}
	return "", false
}
