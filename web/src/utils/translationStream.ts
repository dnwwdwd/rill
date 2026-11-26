const CJK = /[\u3400-\u9fff\u3040-\u30ff\uac00-\ud7af]/;
const CJKPunctuation = /[，。！？；：、（）【】「」『』“”‘’·…—]/;
const NoSpaceBefore = /[，。！？；：、）】」』”’,.!?;:)\]}]/;
const NoSpaceAfter = /[（【「『“‘(\[{]/;

function separator(previous: string, next: string): string {
  const last = previous.slice(-1);
  const first = next.slice(0, 1);
  if (!last || !first) return '';
  if (NoSpaceBefore.test(first) || NoSpaceAfter.test(last)) return '';
  if (CJKPunctuation.test(last)) return '';
  if (CJK.test(last) && CJK.test(first)) return '';
  return ' ';
}

// 流式翻译按原始 HTML 文本节点逐段下发。一个自然段里的行内链接、加粗等
// 会把句子拆成多个片段，直接一段一个 <p> 会让译文在句中断行。这里把已到达
// 的片段按行内文本拼接，最终完成后再用完整 HTML 替换。
export function joinTranslationSegments(segments: Array<string | null | undefined>): string {
  const parts = segments
    .filter((segment): segment is string => Boolean(segment?.trim()))
    .map((segment) => segment.trim());
  if (parts.length === 0) return '';
  let result = parts[0];
  for (let index = 1; index < parts.length; index += 1) {
    result += separator(parts[index - 1], parts[index]) + parts[index];
  }
  return result
    .replace(/\s+/g, ' ')
    .replace(/\s+([，。！？；：、）】」”’,.!?;:)\]])/g, '$1');
}
