package core

import (
	"slices"
	"testing"
)

func TestCategoriesFollowTheOperatorsOrder(t *testing.T) {
	// Spaces and invisible characters (a pasted zero-width space) do not hide a name.
	got := []string{"万科物业专项", "婚庆", "其他", "美容美发", "母婴", "餐饮美食 ", "养生\u200b头疗", "A 类", "私密 养护", "娱乐休闲"}
	SortCategories(got)
	want := []string{"餐饮美食 ", "美容美发", "养生\u200b头疗", "私密 养护", "娱乐休闲", "母婴", "婚庆", "A 类", "万科物业专项", "其他"}
	if !slices.Equal(got, want) {
		t.Fatal(got)
	}
}
