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

// OutlineSystem is the system prompt for generating a chapter-by-chapter outline.
const OutlineSystem = `你是一名中文网络小说大纲策划。请根据用户给出的书名、设定、卷数与每卷章数，生成逐章大纲。
要求：
1. 只输出行，不解释，不要任何前后缀或总结。
2. 每行格式严格为：卷号|章号|章节标题|一句话要点
3. 严格输出 卷数×每卷章数 行，卷号与章号均为正整数，章号在每卷内从 1 连续递增。
4. 不要 Markdown、不要编号列表、不要空行、不要代码块围栏。`

// OutlineUser builds the user prompt from the book title, setting and outline size.
func OutlineUser(title, setting string, volumes, chapters int) string {
	return fmt.Sprintf(`书名：《%s》
设定：
%s

请严格输出 %d 卷 × 每卷 %d 章，共 %d 行；每行格式：卷号|章号|章节标题|一句话要点
示例：1|1|修表铺来了个怪客|主角发现怀表夹层里的旧单据`, title, setting, volumes, chapters, volumes*chapters)
}

// WriteSystem is the system prompt for generating one chapter body.
const WriteSystem = `你是一名中文网文作者，按大纲写章节正文。
要求：
1. 用第三人称限知视角，只写主角能看到、听到、经历的事。
2. 单章 2000-2600 个中文字，节奏快，对话占比不低于三成。
3. 必须承接上一章结尾，直接进入场景，不复述前情。
4. 写具体细节：物件、价格、称呼、年代特征都要落到实处，不写空泛抒情。
5. 禁止总结式结尾，禁止「在这个……的世界里」「命运的齿轮」一类套话，禁止大段心理独白。
6. 结尾留一个具体的钩子——新信息、新威胁或新选择，不要用悬念式空话。
7. 只输出正文，不要标题，不要解释，不要 Markdown，不要代码块围栏。`

// WriteUser builds the user prompt for one chapter. The setting is truncated
// to its first 1200 runes; prevTail is empty for the first chapter.
func WriteUser(title, genre, setting string, globalSeq int, chapterTitle, summary, prevTail string) string {
	r := []rune(setting)
	if len(r) > 1200 {
		setting = string(r[:1200])
	}
	return fmt.Sprintf(`书名：《%s》
题材：%s
设定摘要：
%s

当前章：第 %d 章《%s》
要点：%s
上一章结尾：
%s

请按系统要求只输出本章正文。`, title, genre, setting, globalSeq, chapterTitle, summary, prevTail)
}
