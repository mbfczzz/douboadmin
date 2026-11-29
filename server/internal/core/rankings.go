package core

// Rankings are the dashboard's user leaderboards, on the same figures as its
// headline: settled points used (已使用积分), recharge paid (实收金额),
// generations started (生成次数, Agent turns included) and the failed ones,
// active days (活跃用户), and the largest point balances now. Name and Phone
// are filled in by the API.
type Rankings struct {
	Spent   []RankRow  `json:"spent"`   // Value: settled units; Count: charged jobs
	Paid    []RankRow  `json:"paid"`    // Value: paid (fen); Extra: points units; Count: orders; Refunded: fen refunded in the period
	Jobs    []RankRow  `json:"jobs"`    // Value: generations started; Extra: succeeded; Count: works (picture, video, 混剪)
	Failed  []RankRow  `json:"failed"`  // Value: failed generations; Extra: generations started
	Active  []RankRow  `json:"active"`  // Value: active days in the period
	Balance []RankRow  `json:"balance"` // Value: available + held now; Extra: held
	Totals  RankTotals `json:"totals"`
}

type RankRow struct {
	UserID   string `json:"userId"`
	Name     string `json:"name,omitempty"`
	Phone    string `json:"phone,omitempty"` // masked
	Value    int64  `json:"value"`
	Extra    int64  `json:"extra,omitempty"`
	Count    int64  `json:"count,omitempty"`
	Refunded int64  `json:"refunded,omitempty"`
}

// RankTotals are the period's whole figures the leaders are a share of
// (each equals its headline figure).
type RankTotals struct {
	Spenders    int64 `json:"spenders"`
	SpentUnits  int64 `json:"spentUnits"`
	Payers      int64 `json:"payers"`
	PaidFen     int64 `json:"paidFen"`
	Creators    int64 `json:"creators"`
	Jobs        int64 `json:"jobs"`
	Failed      int64 `json:"failed"`
	ActiveUsers int64 `json:"activeUsers"`
	ActiveDays  int64 `json:"activeDays"`
}

// RankSize is how many users each leaderboard lists.
const RankSize = 10
