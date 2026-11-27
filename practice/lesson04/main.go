package main

import "fmt"

func main() {
	scores := []int{1, 2, 3, 4, 5}

	worst, best, average := calc(scores...)
	fmt.Println("最低点:", worst)
	fmt.Println("最高点:", best)
	fmt.Println("平均点:", average)

	isPassed := makePassChecker(3)
	passCount := 0

	for _, score := range scores {
		if isPassed(score) {
			passCount++
		}
	}
	fmt.Println("合格者数:", passCount)
}

func calc(scores ...int) (int, int, float64) {
	worst := scores[0]
	best := scores[0]
	sum := 0

	for _, score := range scores {
		sum += score
		if score < worst {
			worst = score
		}
		if score > best {
			best = score
		}
	}

	average := float64(sum) / float64(len(scores))
	return worst, best, average
}

func makePassChecker(passMark int) func(int) bool {
	return func(score int) bool {
		return score >= passMark
	}
}