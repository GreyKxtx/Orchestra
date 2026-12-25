package size

import "os"

func width() (int, error) {
	info, err := os.Stat("/dev/tty")
	if err != nil {
		return 0, err
	}
	return int(info.Size()), nil
}
