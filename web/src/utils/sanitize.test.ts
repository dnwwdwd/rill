import { describe, expect, it } from 'vitest';
import { sanitizeArticleHtml } from '@/utils/sanitize';

// REQ-058：内联视频播放器不得被前端净化器剥掉（后端已限定 http(s) 地址）。
describe('sanitizeArticleHtml', () => {
  it('keeps inline video elements with playback attributes', () => {
    const html =
      '<p>视频</p><video src="https://video.twimg.com/clip.mp4" controls="" playsinline="" poster="https://video.twimg.com/p.jpg" preload="metadata"></video>';
    const output = sanitizeArticleHtml(html);
    expect(output).toContain('<video src="https://video.twimg.com/clip.mp4"');
    expect(output).toContain('poster="https://video.twimg.com/p.jpg"');
    expect(output).toContain('controls');
  });

  it('still strips scripts and event handlers', () => {
    const output = sanitizeArticleHtml('<video src="x.mp4" onclick="evil()" onerror="evil()"></video><script>bad()</script>');
    expect(output).not.toContain('onclick');
    expect(output).not.toContain('<script');
  });
});
