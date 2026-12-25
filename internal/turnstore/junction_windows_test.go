package turnstore

import "os/exec"

// junction links a folder where symbolic links need a right the user may lack.
func junction(target, link string) error {
	return exec.Command("cmd", "/c", "mklink", "/J", link, target).Run()
}
