package main

import "fmt"

func main(){
	var a int = 10
	b := 2

	fmt.Println(add(a,b))
	fmt.Println(substract(a,b))
	fmt.Println(multiply(a,b))
	fmt.Println(divide(a,b))
}

func add(a,b int) int{
	return a+b
}

func substract(a,b int)int{
	return a-b
}

func multiply(a,b int)int{
	return a*b
}

func divide(a,b int)int{
	return a/b
}