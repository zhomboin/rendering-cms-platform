-- name: UpsertPublishedArticleFromImport :one
insert into articles (
  slug,
  article_name,
  title,
  summary,
  body_mdx,
  status,
  tags,
  featured,
  featured_rank,
  featured_at,
  cover_image_url,
  published_at,
  author_id
) values (
  $1, $2, $3, $4, $5, 'published', $6, $7, $8, $9, $10, $11, $12
)
on conflict (slug)
do update set
  article_name = excluded.article_name,
  title = excluded.title,
  summary = excluded.summary,
  body_mdx = excluded.body_mdx,
  status = 'published',
  tags = excluded.tags,
  featured = excluded.featured,
  featured_rank = excluded.featured_rank,
  featured_at = excluded.featured_at,
  cover_image_url = excluded.cover_image_url,
  published_at = excluded.published_at,
  author_id = excluded.author_id,
  updated_at = now()
returning
  article_id,
  slug,
  article_name,
  title,
  summary,
  body_mdx,
  status,
  tags,
  featured,
  featured_rank,
  featured_at,
  cover_image_url,
  published_at,
  author_id,
  created_at,
  updated_at,
  version,
  search_vector;
