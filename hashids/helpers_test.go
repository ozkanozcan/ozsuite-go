package hashids_test

import (
	"errors"
	"fmt"
)

func errorsIs(err, target error) bool { return errors.Is(err, target) }

func fmtAll(v any) string {
	return fmt.Sprintf("%v|%+v|%#v|%s", v, v, v, v)
}
