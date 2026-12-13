package goutils

// Intersect 求两个切片的交集，结果去重并保持 a 中首次出现的顺序。任一入参为 nil/空则返回空切片。
// T 需为可比较类型（基本类型、指针、字段均可比较的结构体等）；不可比较类型（切片、map、函数）编译期报错。
func Intersect[T comparable](a, b []T) []T {
	set := make(map[T]struct{}, len(b))
	for _, v := range b {
		set[v] = struct{}{}
	}
	result := make([]T, 0, len(a))
	seen := make(map[T]struct{}, len(a))
	for _, v := range a {
		if _, ok := set[v]; !ok {
			continue
		}
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		result = append(result, v)
	}
	return result
}
