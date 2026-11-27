package main

import "fmt"

func main(){
	var score1 int = 49
	var score2 int = 40
	var score3 int = 30
	const full_score int =100
	ave :=float64(score1+score2+score3)/3


	fmt.Println(score1)
	fmt.Println(score2)
	fmt.Println(score3)
	fmt.Println(full_score)
	fmt.Println(score1+score2+score3)
	fmt.Println(ave)


}


