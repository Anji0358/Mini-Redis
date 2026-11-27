package main

import "fmt"

func main() {
	times := []int{310, 295, 325}
	sum := 0
	fastest := times[0]

	for _, seconds := range times {
		sum += seconds
		if seconds < fastest {
			fastest = seconds
		}

		if seconds <= 300 {
			fmt.Println(seconds, "秒: 目標達成")
		} else {
			fmt.Println(seconds, "秒: 目標未達")
		}
	}

	average := float64(sum) / float64(len(times))

	fmt.Println("合計:", sum, "秒")
	fmt.Println("平均:", average, "秒")
	fmt.Println("最速:", fastest, "秒")

	switch {
	case average < 300:
		fmt.Println("速い")
	case average < 320:
		fmt.Println("標準")
	default:
		fmt.Println("ゆっくり")
	}
}