package store

// 企业微信通知: messages waiting or sent, the notifier's state (its leader
// lease, failed-job cursor, balance level, 开通申请 and payments told) and
// the failure groups being merged.
func init() {
	register(
		Table{Name: "wecom_notices", Comment: "企业微信通知记录（待发送、已发送、发送失败）", Cols: []Col{
			c("kind", Key), c("level", Key), c("title", Short), c("body", Text),
			c("status", Key), c("attempts", Int), c("queuedAt", Time), c("seq", Int), c("nextAt", Time), c("sentAt", Time), c("error", Text), c("card", JSON),
		}, Indexes: []string{"status"}},
		Table{Name: "wecom_state", Comment: "企业微信通知的运行状态；id = leader / failures / balance / registrations / payments", Cols: []Col{
			c("value", JSON),
		}},
		Table{Name: "wecom_groups", Comment: "企业微信通知中合并的同类生成报错；id = 摘要(模型:错误)", Cols: []Col{
			c("value", JSON),
		}},
	)
}
