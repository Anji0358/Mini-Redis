package main

import "fmt"

func main() {
	names := [3]string{"a", "b", "c"}

	// 変更前の配列を、独立したスライスに保存する
	saved := make([]string, len(names))
	copy(saved, names[:])

	part := names[:2]
	part[1] = "d"

	fmt.Println("変更前のコピー:", saved) // [a b c]
	fmt.Println("変更後の配列:", names)  // [a d c]

	part = append(part, "add")

	fmt.Println("追加後のスライス:", part)
	fmt.Println("長さ:", len(part), "容量:", cap(part))
	fmt.Println("追加後の配列:", names) // [a d add]
}