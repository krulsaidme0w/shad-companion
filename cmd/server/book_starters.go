package main

import (
	"strings"

	studydata "github.com/krulsaidme0w/rmshad/internal/study"
)

type reviewedBookProblem struct {
	topic, number string
	page          int
	prompt        string
}

// Page numbers refer to these PDFs, including front matter. The prompts
// restate the exercises and preserve the original mathematical conditions.
var reviewedBookEditions = map[string]struct {
	size     int64
	problems []reviewedBookProblem
}{
	"OpenStax - Calculus Volume 2.pdf": {47350759, []reviewedBookProblem{
		{"Телескопические суммы", "5.2 #112", 418, `Найдите сумму ряда \(\sum_{n=1}^{\infty}\frac{1}{n(n+1)(n+2)}\).`},
		{"Телескопические суммы", "5.2 #113", 418, `Вычислите \(\sum_{n=2}^{\infty}\frac{2}{n^3-n}\).`},
		{"Телескопические суммы", "5.2 #114", 418, `Для целого \(N\geq 1\) выразите через \(N\) сумму \(\sum_{n=1}^{\infty}\frac{1}{n(n+N)}\).`},
	}},
	"Jim Hefferon - Linear Algebra.pdf": {7626685, []reviewedBookProblem{
		{"Геометрический смысл определителя", "IV.II.1 #1.15", 370, `Прямоугольник \([2,4]\times[2,5]\) подвергается линейному преобразованию, заданному \(T(x,y)=(2x+3y,4x-y)\). Найдите площадь образа.`},
		{"Геометрический смысл определителя", "IV.II.1 #1.22", 370, `Обязательно ли линейное преобразование плоскости, сохраняющее площади, сохраняет длины? Докажите ответ или приведите контрпример.`},
	}},
	"Grinstead and Snell - Introduction to Probability.pdf": {2270878, []reviewedBookProblem{
		{"Условная вероятность", "4.1 #3", 150, `Правильный кубик бросают два раза. Найдите вероятность того, что сумма больше 7, в каждом случае: первый результат равен 4, больше 3, равен 1 или меньше 5.`},
		{"Условная вероятность", "4.1 #6", 151, `Из карточек с числами 2, 4, 6, 8, 10 три раза равновероятно тянут по одной с возвращением. При условии, что сумма равна 12, найдите вероятность того, что 2 вытянули ровно два раза.`},
		{"Независимость событий", "4.1 #7", 151, `Правильную монету бросают дважды. Пусть \(A\) — орёл в первом броске, \(B\) — орёл во втором, \(C\) — оба результата одинаковы. Докажите, что эти события независимы попарно, но не в совокупности.`},
		{"Математическое ожидание и дисперсия", "6.2 #2", 263, `Случайная величина \(X\) принимает значения \(0,1,2,4\) с вероятностями \(1/3,1/3,1/6,1/6\) соответственно. Найдите \(\mathbb E X\), \(\operatorname{Var}(X)\) и стандартное отклонение.`},
		{"Математическое ожидание и дисперсия", "6.2 #4", 263, `Известно, что \(\mathbb E X=100\) и \(\operatorname{Var}(X)=15\). Найдите \(\mathbb E(X^2)\), \(\mathbb E(3X+10)\), \(\mathbb E(-X)\), \(\operatorname{Var}(-X)\) и стандартное отклонение \(-X\).`},
		{"Линейность математического ожидания", "6.1 #16(a)", 249, `У каждого из шести правильных кубиков пять граней дают 0, а шестая — по одному из чисел от 1 до 6, своё для каждого кубика. Найдите ожидаемую сумму без построения её распределения.`},
	}},
}

func (book practiceBook) reviewedProblems() []reviewedBookProblem {
	edition := reviewedBookEditions[book.PDF.Route]
	if book.size != edition.size {
		return nil
	}
	return edition.problems
}

func reviewedBookProblems(books []practiceBook, topic string) []studydata.BookProblem {
	var problems []studydata.BookProblem
	for _, book := range books {
		for _, problem := range book.reviewedProblems() {
			if strings.EqualFold(problem.topic, topic) {
				problems = append(problems, studydata.BookProblem{
					Prompt: problem.prompt,
					Source: studydata.Page{Title: book.Title + " · " + problem.number, Route: book.route, Number: problem.page},
				})
			}
		}
	}
	return problems
}

func (t *studyTopic) addBookStarter(books []practiceBook) {
	if problems := reviewedBookProblems(books, t.Title); len(problems) > 0 {
		t.addTask(t.bookTask(problems[0]))
	}
}
