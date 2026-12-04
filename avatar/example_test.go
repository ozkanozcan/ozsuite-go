package avatar_test

import (
	"fmt"

	"github.com/ozkanozcan/ozsuite-go/avatar"
)

func Example() {
	a := avatar.New(avatar.DefaultConfig()).Create("Joko Widodo")

	fmt.Println(a.Initials())
	fmt.Println(a.WithShape(avatar.Square).Shape())
	fmt.Println(a.Create("uyab@example.net").WithSize(80).Gravatar())
	// Output:
	// JW
	// square
	// https://www.gravatar.com/avatar/0c5cbf5a8762d91d930795a6107b2ce5814a6ab26e60c7ec6b75bc81c7dfe3ee?s=80
}
