package core

import (
	"slices"
	"testing"
)

func TestCategoriesFollowTheOperatorsOrder(t *testing.T) {
	got := []string{"婚庆", "其他", "美容美发", "母婴", "餐饮美食 ", "养生头疗", "A 类", "私密养护", "娱乐休闲"}
	SortCategories(got)
	want := []string{"餐饮美食 ", "美容美发", "养生头疗", "私密养护", "娱乐休闲", "母婴", "婚庆", "A 类", "其他"}
	if !slices.Equal(got, want) {
		t.Fatal(got)
	}
}
