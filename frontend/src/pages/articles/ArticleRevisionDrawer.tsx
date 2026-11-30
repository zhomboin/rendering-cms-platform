import { useMemo, useState } from 'react';
import { Alert, App, Button, Drawer, Skeleton, Space, Table, Tooltip, Typography } from 'antd';
import { useQuery } from '@tanstack/react-query';
import {
  getArticleRevision,
  listArticleRevisions,
  type AdminArticleRecord,
  type ArticleFormData,
  type ArticleRevisionSummary,
} from '../../api/articles';
import { revisionListColumns, formatRevisionTime } from './articleRevisionColumns';
import { normalizeArticleTags } from './articleTags';
import { diffLines } from './revisionDiff';

const { Text } = Typography;

export function ArticleRevisionDrawer({
  id,
  currentArticle,
  open,
  onClose,
  onRestore,
}: {
  id: string;
  currentArticle?: AdminArticleRecord;
  open: boolean;
  onClose: () => void;
  onRestore: (values: ArticleFormData) => void;
}) {
  const { modal, message } = App.useApp();
  const [selectedVersion, setSelectedVersion] = useState<number | null>(null);
  const isEditableArticle =
    currentArticle?.status === 'draft' || currentArticle?.status === 'private';
  const revisionsQuery = useQuery({
    queryKey: ['article-revisions', id],
    queryFn: () => listArticleRevisions(id),
    enabled: open,
  });

  const revisionDetailQuery = useQuery({
    queryKey: ['article-revision', id, selectedVersion],
    queryFn: () => getArticleRevision(id, selectedVersion as number),
    enabled: open && selectedVersion !== null,
  });

  const revisionDetail = revisionDetailQuery.data;
  const revisionMetaChanges = useMemo(() => {
    if (!currentArticle || !revisionDetail) return [];
    const changes: Array<{ label: string; current: string; revision: string }> = [];
    const compare = (label: string, currentValue: string, revisionValue: string) => {
      if (currentValue !== revisionValue) {
        changes.push({
          label,
          current: currentValue || '（空）',
          revision: revisionValue || '（空）',
        });
      }
    };
    compare('标题', currentArticle.title, revisionDetail.title);
    compare('英文名', currentArticle.articleName, revisionDetail.articleName);
    compare('摘要', currentArticle.summary ?? '', revisionDetail.summary ?? '');
    compare('标签', (currentArticle.tags ?? []).join('、'), (revisionDetail.tags ?? []).join('、'));
    compare(
      '首页精选',
      currentArticle.featured ? '是' : '否',
      revisionDetail.featured ? '是' : '否',
    );
    compare(
      '精选排序',
      String(currentArticle.featuredRank ?? 100),
      String(revisionDetail.featuredRank ?? 100),
    );
    compare('封面图片', currentArticle.coverImageUrl ?? '', revisionDetail.coverImageUrl ?? '');
    return changes;
  }, [currentArticle, revisionDetail]);

  const revisionBodyDiff = useMemo(() => {
    if (!revisionDetail) return [];
    return diffLines(currentArticle?.bodyMdx ?? '', revisionDetail.bodyMdx ?? '');
  }, [currentArticle, revisionDetail]);

  const handleRestoreRevision = () => {
    if (!revisionDetail || !currentArticle) return;
    modal.confirm({
      title: `恢复到 v${revisionDetail.version}？`,
      content: '该版本内容会载入编辑器并暂存为本地草稿，不会自动保存；请检查内容后手动保存草稿。',
      okText: '载入版本',
      cancelText: '取消',
      onOk: () => {
        const restoredValues: ArticleFormData = {
          title: revisionDetail.title,
          slug: currentArticle.slug,
          articleName: revisionDetail.articleName,
          summary: revisionDetail.summary ?? '',
          tags: normalizeArticleTags(revisionDetail.tags ?? []),
          bodyMdx: revisionDetail.bodyMdx ?? '',
          featured: revisionDetail.featured ?? false,
          featuredRank: revisionDetail.featuredRank ?? 100,
          featuredAt: revisionDetail.featuredAt ?? null,
          coverImageUrl: revisionDetail.coverImageUrl ?? '',
        };
        onRestore(restoredValues);
        setSelectedVersion(null);
        onClose();
        message.success('已载入历史版本内容，确认后保存草稿');
      },
    });
  };

  return (
    <Drawer
      title="历史版本"
      placement="right"
      size={560}
      open={open}
      onClose={() => {
        onClose();
        setSelectedVersion(null);
      }}
    >
      {selectedVersion === null ? (
        <Table<ArticleRevisionSummary>
          size="small"
          rowKey="version"
          loading={revisionsQuery.isLoading}
          dataSource={revisionsQuery.data ?? []}
          pagination={{ pageSize: 8, showSizeChanger: false }}
          onRow={(record) => ({
            onClick: () => setSelectedVersion(record.version),
            style: { cursor: 'pointer' },
          })}
          columns={revisionListColumns(currentArticle?.version)}
        />
      ) : (
        <Space direction="vertical" size={16} style={{ width: '100%' }}>
          <div className="revision-drawer__toolbar">
            <Button size="small" onClick={() => setSelectedVersion(null)}>
              ← 返回版本列表
            </Button>
            <Tooltip
              title={
                isEditableArticle ? '' : '请先将文章恢复为可编辑状态（草稿或私有），再载入历史版本'
              }
            >
              <span>
                <Button
                  type="primary"
                  size="small"
                  disabled={!isEditableArticle || !revisionDetail}
                  onClick={handleRestoreRevision}
                >
                  恢复此版本
                </Button>
              </span>
            </Tooltip>
          </div>

          {revisionDetailQuery.isLoading && <Skeleton active paragraph={{ rows: 6 }} />}
          {revisionDetailQuery.error && (
            <Alert
              type="error"
              showIcon
              title={
                revisionDetailQuery.error instanceof Error
                  ? revisionDetailQuery.error.message
                  : '修订版本读取失败'
              }
            />
          )}
          {revisionDetail && (
            <>
              <div>
                <Text type="secondary" style={{ fontSize: 12 }}>
                  对比方向：当前内容 → v{revisionDetail.version}（
                  {formatRevisionTime(revisionDetail.updatedAt)} 的快照）。
                </Text>
              </div>

              {revisionMetaChanges.length > 0 ? (
                <div className="revision-meta">
                  {revisionMetaChanges.map((change) => (
                    <div className="revision-meta__row" key={change.label}>
                      <span className="revision-meta__label">{change.label}</span>
                      <span className="revision-meta__value revision-meta__value--current">
                        {change.current}
                      </span>
                      <span className="revision-meta__arrow">→</span>
                      <span className="revision-meta__value revision-meta__value--target">
                        {change.revision}
                      </span>
                    </div>
                  ))}
                </div>
              ) : (
                <Text type="secondary">元数据无差异。</Text>
              )}

              <div>
                <Text type="secondary" style={{ fontSize: 12, display: 'block', marginBottom: 8 }}>
                  正文差异：绿色为 v{revisionDetail.version}{' '}
                  内容（恢复后生效），红色为当前内容（恢复后移除）。
                </Text>
                {revisionBodyDiff === null ? (
                  <Alert type="info" showIcon title="正文较长，已省略逐行对比。仍可载入此版本。" />
                ) : revisionBodyDiff.every((line) => line.type === 'same') ? (
                  <Alert type="info" showIcon title="正文无差异" />
                ) : (
                  <div className="revision-diff">
                    {revisionBodyDiff.map((line, index) => (
                      <div
                        key={index}
                        className={`revision-diff__line revision-diff__line--${line.type}`}
                      >
                        {line.type === 'add' ? '+ ' : line.type === 'remove' ? '− ' : '  '}
                        {line.text || ' '}
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </>
          )}
        </Space>
      )}
    </Drawer>
  );
}
