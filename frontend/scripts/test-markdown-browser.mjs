import assert from 'node:assert/strict';
import { after, before, test } from 'node:test';
import { chromium } from 'playwright';
import { createServer } from 'vite';
import { fileURLToPath } from 'node:url';

let server, browser, origin;
before(async () => {
  server = await createServer({
    root: fileURLToPath(new URL('../', import.meta.url)),
    logLevel: 'error',
    define: { 'import.meta.env.VITE_API_BASE': JSON.stringify('/api/v1') },
    server: { host: '127.0.0.1', port: 0 },
  });
  await server.listen();
  origin = `http://127.0.0.1:${server.httpServer.address().port}`;
  browser = await chromium.launch({ headless: true });
});
after(async () => {
  try {
    await browser?.close();
  } finally {
    await server?.close();
  }
});

const source = [
  '# 一级',
  '## **二级** `code`',
  '### 三级',
  '#### 四级',
  '##### 五级',
  '###### 六级',
  '## 重复',
  '## 重复',
  '| 名称 | 说明 |\n| --- | --- |\n| <init> | 构造<br />方法 |',
  '1. 有序列表\n   - 嵌套列表',
  '~~~java\n# 不进目录\n~~~',
].join('\n\n');

async function setup(t, route, body = source, viewport = { width: 1440, height: 1000 }) {
  const context = await browser.newContext({ viewport });
  t.after(() => context.close());
  await context.addInitScript(() => {
    localStorage.setItem('rendering-cms-token', 'markdown-fixture');
    localStorage.setItem(
      'rendering-cms-user',
      JSON.stringify({ userId: 'markdown-editor', role: 'editor' }),
    );
  });
  await context.route('**/api/v1/**', (request) =>
    request.fulfill({
      json: [
        {
          articleId: 'markdown-fixture',
          title: '解析回归',
          articleName: 'markdown-fixture',
          bodyMdx: body,
          status: 'draft',
          version: 1,
          tags: [],
          summary: '',
          slug: 'abc123',
        },
      ],
    }),
  );
  const page = await context.newPage();
  page.setDefaultTimeout(8000);
  const errors = [];
  page.on('pageerror', (e) => errors.push(e.message));
  t.after(() => assert.deepEqual(errors, []));
  await page.goto(origin + '/admin/articles/markdown-fixture/' + route);
  return page;
}

test('编辑预览使用同一规则并支持完整标题、表格和安全换行', async (t) => {
  const page = await setup(t, 'edit');
  const preview = page.locator('.mdx-preview__body');
  await preview.locator('h6').waitFor();
  assert.equal(await preview.locator('h1').textContent(), '一级');
  assert.equal(await preview.locator('h2').first().textContent(), '二级 code');
  assert.equal(await preview.locator('table').count(), 1);
  assert.equal(await preview.locator('td').first().textContent(), '<init>');
  assert.equal(await preview.locator('br').count(), 1);
  assert.equal(await preview.locator('ol').count(), 1);
});

test('阅读页目录与正文锚点逐项一致且重复标题可跳转', async (t) => {
  const page = await setup(t, 'read');
  await page.locator('.markdown-content h6').waitFor();
  const headings = await page
    .locator('.markdown-content :is(h1,h2,h3,h4,h5,h6)')
    .evaluateAll((els) => els.map((el) => ({ id: el.id, text: el.textContent })));
  const links = await page
    .locator('.article-reading__toc a')
    .evaluateAll((els) =>
      els.map((el) => ({ id: el.getAttribute('href').slice(1), text: el.textContent })),
    );
  assert.deepEqual(links, headings);
  assert.equal(new Set(headings.map((h) => h.id)).size, headings.length);
  await page.locator('.article-reading__toc a').last().click();
  await page.waitForFunction((id) => {
    const top = document.getElementById(id).getBoundingClientRect().top;
    return top >= 0 && top < window.innerHeight;
  }, headings.at(-1).id);
});

test('手机宽表格只在自身区域滚动', async (t) => {
  const table =
    '| 一 | 二 | 三 | 四 | 五 | 六 |\n| --- | --- | --- | --- | --- | --- |\n| a | b | c | d | e | f |';
  const page = await setup(t, 'read', table, { width: 390, height: 844 });
  await page.locator('.markdown-table table').waitFor();
  const size = await page.locator('.markdown-table').evaluate((el) => ({
    own: el.scrollWidth > el.clientWidth,
    document: document.documentElement.scrollWidth <= window.innerWidth,
  }));
  assert.deepEqual(size, { own: true, document: true });
});

test('AI 更新后保留人工草稿，重新确认后按新版本保存', async (t) => {
  const page = await setup(t, 'edit');
  const editor = page.locator('[data-article-body-editor]');
  await editor.fill('我正在编辑');
  let patched = false;
  await page.route('**/api/v1/admin/articles**', async (route) => {
    const article = {
      articleId: 'markdown-fixture',
      articleName: 'markdown-fixture',
      slug: 'abc123',
      version: 2,
      title: '新文章',
      bodyMdx: 'AI 的修改',
      status: 'draft',
      tags: [],
      summary: '',
    };
    if (route.request().method() === 'PATCH') {
      assert.equal(new URL(route.request().url()).searchParams.get('expectedVersion'), '2');
      assert.equal(route.request().postDataJSON().bodyMdx, '我正在编辑');
      patched = true;
      return route.fulfill({ json: { ...article, version: 3 } });
    }
    return route.fulfill({ json: [article] });
  });
  await page.reload();
  await page.getByText('服务器已有新版本，本地修改已保留').waitFor();
  assert.equal(await editor.inputValue(), '我正在编辑');
  const save = page.getByRole('button', { name: '保存草稿' });
  assert.equal(await save.isDisabled(), true);
  await page.getByRole('button', { name: '基于新版继续编辑' }).click();
  await save.click();
  await page.getByText('草稿已保存', { exact: true }).waitFor();
  assert.equal(patched, true);
});

test('错误预览不执行表达式，修正后不会保留旧错误', async (t) => {
  const page = await setup(t, 'edit', '{window.__markdownExecuted = true}');
  await page.getByText('正文解析失败', { exact: true }).waitFor();
  assert.equal(await page.evaluate(() => window.__markdownExecuted), undefined);
  await page.locator('[data-article-body-editor]').fill('#### 修正后的标题');
  await page.locator('.mdx-preview__body h4').waitFor();
  assert.equal(await page.getByText('正文解析失败', { exact: true }).count(), 0);
});

test('浏览器暂存失败时，版本冲突后仍保留本页输入', async (t) => {
  const page = await setup(t, 'edit');
  const editor = page.locator('[data-article-body-editor]');
  await editor.waitFor();
  await page.evaluate(() => {
    const write = Storage.prototype.setItem;
    Storage.prototype.setItem = function (key, value) {
      if (key.startsWith('rendering-cms-article-editor-draft:')) throw new Error('没有可用空间');
      return write.call(this, key, value);
    };
  });
  await editor.fill('未保存的修改');
  await page.route('**/api/v1/admin/articles**', (route) => {
    if (route.request().method() === 'PATCH')
      return route.fulfill({ status: 409, json: { error: '版本已变化' } });
    return route.fulfill({
      json: [
        {
          articleId: 'markdown-fixture',
          articleName: 'markdown-fixture',
          slug: 'abc123',
          title: '新版本',
          status: 'draft',
          version: 2,
          bodyMdx: '云端稿',
          tags: [],
        },
      ],
    });
  });
  await page.getByRole('button', { name: '保存草稿' }).click();
  await page.getByText('服务器已有新版本，本地修改已保留').waitFor();
  assert.equal(await editor.inputValue(), '未保存的修改');
});
