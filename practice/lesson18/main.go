package main

import (
	"fmt"
	"sync"
)

func SumSquares(nums []int) int {
	// TODO: 要素ごとに二乗を計算し、すべての計算が終わってから合計する。
	var wg sync.WaitGroup
	squares := make([]int, len(nums))
	wg.Add(len(nums))

	for i, num := range nums {
		go func() {
			defer wg.Done()
			squares[i] += num * num
		}()
	}
	wg.Wait()
	var sum int
	for _, num := range squares {
		sum += num
	}
	return sum
}

func CountWords(batches [][]string) map[string]int {
	// TODO: リストごとに処理を起動し、共有の map に単語の回数を集計する。
	var wg sync.WaitGroup
	var mu sync.Mutex
	result := make(map[string]int)

	for _, batch := range batches {
		wg.Go(func() {
			for _, word := range batch {
				mu.Lock()
				result[word]++
				mu.Unlock()
			}
		})
	}

	wg.Wait()
	return result
}

func main() {
	fmt.Printf("sum=%d\n", SumSquares([]int{2, -3, 4}))

	counts := CountWords([][]string{
		{"go", "redis", "go"},
		{"redis", "go"},
	})
	fmt.Printf("go=%d redis=%d\n", counts["go"], counts["redis"])
}
