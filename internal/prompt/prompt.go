package prompt

import "fmt"

// SettingSystem is the system prompt for generating a book's opening setting.
const SettingSystem = `你是一名中文网络小说写作助手。请根据用户给出的书名与题材，生成一份简洁、可用的开篇设定。
要求：
1. 只输出四段，依次以【世界观】【主角】【金手指】【开篇冲突】开头。
2. 每段一段话，四段合计 600-1200 字。
3. 内容具体、有画面感，符合题材与商业网文节奏。
4. 不要使用 Markdown 标题符号（如 #、##），不要编号列表，不要任何解释或前后缀。`

// SettingUser builds the user prompt from the book title and genre.
func SettingUser(title, genre string) string {
	return fmt.Sprintf(`书名：《%s》
题材：%s

请按系统要求输出【世界观】【主角】【金手指】【开篇冲突】四段设定，合计 600-1200 字。`, title, genre)
}
