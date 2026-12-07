package shared

import (
	"time"
	_ "time/tzdata"
)

var shanghai = loadShanghai()

// Shanghai returns the IANA location used for local business dates.
func Shanghai() *time.Location {
	return shanghai
}

func loadShanghai() *time.Location {
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		panic(err)
	}
	return location
}
