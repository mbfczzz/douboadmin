package provider

import "doubo/server/internal/llm"

// ChatNoticeError (an execution's errorType): a chat turn (or an AI混剪) failed on the
// platform's side (busy, a dropped connection, too slow, interrupted) or was
// stopped, in words that say nothing of the platform's insides and tell the
// user what to do; shown as written (api presentJob). Unlike ChatInputError
// it still alerts the operator (企业微信「生成失败」).
const ChatNoticeError = "chat_notice"

func chatNotice(message string) error { return &llm.Error{Message: message, Notice: true} }

// materialError: a material the turn cannot read, said so the user can act;
// a store problem (no OSS, a broken record) stays the platform's.
func materialError(err error) error {
	switch err.Error() {
	case "参考素材不可用": // deleted, or not the user's
		return &llm.Error{Message: "有素材已删除或不可用，请重新上传后再发", User: true}
	case "无法读取参考素材":
		return chatNotice("素材暂时读取不到，请稍后重新发送")
	}
	return err
}
