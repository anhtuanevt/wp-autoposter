package ai

import "context"

type ContentType string

const (
	ContentTypeProductReview ContentType = "product_review"
	ContentTypeHowToGuide    ContentType = "how_to_guide"
	ContentTypeNewsUpdate    ContentType = "news_update"
)

type GenerateRequest struct {
	Topic       string      `json:"topic"`
	Outline     string      `json:"outline,omitempty"`
	ContentType ContentType `json:"content_type"`
	Language    string      `json:"language,omitempty"`
	MaxTokens   int         `json:"max_tokens,omitempty"`
	Temperature float64     `json:"temperature,omitempty"`
}

type GenerateResponse struct {
	Content string `json:"content"`
	Model   string `json:"model"`
	Tokens  int    `json:"tokens"`
}

type Generator interface {
	Generate(ctx context.Context, req *GenerateRequest) (*GenerateResponse, error)
	Name() string
}

func (r *GenerateRequest) language() string {
	if r.Language == "" {
		return "English"
	}
	return r.Language
}

func (r *GenerateRequest) maxTokens() int {
	if r.MaxTokens == 0 {
		return 2048
	}
	return r.MaxTokens
}

func (r *GenerateRequest) temperature() float64 {
	if r.Temperature == 0 {
		return 0.7
	}
	return r.Temperature
}

func buildPrompt(req *GenerateRequest) string {
	var outline string
	if req.Outline != "" {
		outline = "\n\nFollow this outline:\n" + req.Outline
	}

	switch req.ContentType {
	case ContentTypeProductReview:
		return productReviewPrompt(req.Topic, req.language(), outline)
	case ContentTypeHowToGuide:
		return howToGuidePrompt(req.Topic, req.language(), outline)
	case ContentTypeNewsUpdate:
		return newsUpdatePrompt(req.Topic, req.language(), outline)
	default:
		return generalPrompt(req.Topic, req.language(), outline)
	}
}

const affiliateDisclosure = "\n\n---\n*Disclosure: This post may contain affiliate links. If you purchase through these links, we may earn a commission at no extra cost to you.*\n"

const ctaSection = "\n\n## Take Action\n\nFound this helpful? Share it with others who might benefit, and bookmark this page for future reference!\n"

func productReviewPrompt(topic, language, outline string) string {
	return `You are an expert product reviewer writing for a tech and product blog.

Write a comprehensive product review article about: ` + topic + `

Language: ` + language + outline + `

Requirements:
- Start with an engaging H1 title
- Write a compelling introduction (hook the reader within the first paragraph)
- Include a "Product Overview" section with key specifications
- Create a "Pros and Cons" section using markdown lists
- Add detailed "Design & Build Quality" section
- Add "Performance & Features" section
- Add a "Value for Money" analysis
- Include a "Rating" section (score out of 5 with breakdown)
- End with a "Verdict" section with clear recommendation
- Use SEO-friendly headings (H2, H3)
- Write naturally with varied sentence structure
- Include the affiliate disclosure at the end` + affiliateDisclosure + ctaSection + `
Output clean markdown. No meta-commentary.`
}

func howToGuidePrompt(topic, language, outline string) string {
	return `You are a skilled technical writer creating a how-to guide.

Write a detailed how-to guide about: ` + topic + `

Language: ` + language + outline + `

Requirements:
- Start with an engaging H1 title that includes the action
- Write an introduction explaining what the reader will learn
- Include a "What You'll Need" or "Prerequisites" section
- Break instructions into numbered steps with H2/H3 headings
- Each step should have clear, concise instructions
- Add tips, notes, or warnings where appropriate using blockquotes
- Include a "Troubleshooting" section for common issues
- End with a "Summary" or "Next Steps" section
- Use code blocks for any commands or code snippets
- Keep instructions beginner-friendly but informative
- Use SEO-friendly headings throughout
- Include the affiliate disclosure at the end` + affiliateDisclosure + ctaSection + `
Output clean markdown. No meta-commentary.`
}

func newsUpdatePrompt(topic, language, outline string) string {
	return `You are a news journalist covering industry updates.

Write a news/update article about: ` + topic + `

Language: ` + language + outline + `

Requirements:
- Start with a clear, informative H1 headline
- Lead with the most important information (inverted pyramid style)
- Write a strong lede paragraph answering who, what, when, where, why
- Add context and background in subsequent paragraphs
- Include quotes (fictional but realistic) from relevant sources if appropriate
- Provide analysis of what this means for the industry/readers
- Add a "Key Takeaways" section with bullet points
- Link related topics or previous coverage contextually
- End with a forward-looking conclusion
- Use SEO-friendly headings
- Maintain a professional, journalistic tone
- Include the affiliate disclosure at the end` + affiliateDisclosure + ctaSection + `
Output clean markdown. No meta-commentary.`
}

func generalPrompt(topic, language, outline string) string {
	return `You are an expert content writer for a product and technology blog.

Write a high-quality blog post about: ` + topic + `

Language: ` + language + outline + `

Requirements:
- Start with an engaging H1 title
- Write a compelling introduction
- Use clear H2 and H3 headings to organize content
- Include relevant lists, bullet points, or numbered items where appropriate
- Write in an informative yet approachable tone
- Optimize for SEO with natural keyword usage
- End with a clear conclusion and call to action
- Include the affiliate disclosure at the end` + affiliateDisclosure + ctaSection + `
Output clean markdown. No meta-commentary.`
}
