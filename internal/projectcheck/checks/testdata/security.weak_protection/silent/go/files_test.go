package files

import "crypto/tls"

var local = &tls.Config{InsecureSkipVerify: true}
