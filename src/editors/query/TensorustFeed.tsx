import React from 'react';
import { Button, Stack } from '@grafana/ui';
import { EditorRow } from '@/components/extended/EditorRow';
import type { InfinityColumn, InfinityQuery } from '@/types';

const observed: InfinityColumn = { selector: 'observed_at', text: 'Observed', type: 'timestamp' };
const status: InfinityColumn[] = [observed, { selector: 'item_count', text: 'Visible items', type: 'number' }, { selector: 'cap_reached', text: 'Sample truncated', type: 'boolean' }];

function itemColumns(posts: boolean): InfinityColumn[] {
  const fields: InfinityColumn[] = posts
    ? [
        { selector: 'profile', text: 'Profile', type: 'string' },
        { selector: 'likes', text: 'Likes', type: 'number' },
        { selector: 'comments', text: 'Comments', type: 'number' },
      ]
    : [
        { selector: 'title', text: 'Title', type: 'string' },
        { selector: 'employer', text: 'Employer', type: 'string' },
        { selector: 'location', text: 'Location', type: 'string' },
        { selector: 'salary', text: 'Disclosed pay', type: 'string' },
      ];
  return [observed, { selector: 'published_at', text: 'Published', type: 'timestamp' }, ...fields, { selector: 'url', text: 'Link', type: 'string' }];
}

// A pasted feed defaults to RSS. Keep the address and search the user chose,
// without converting report fragments or touching unrelated data sources.
function publicFeed(value: string) {
  if (!value?.startsWith('https://tools.tensorust.com/research-feeds/') || value.includes('#') || value.includes('$')) {
    return;
  }
  let url: URL;
  try {
    url = new URL(value);
  } catch {
    return;
  }
  const posts = url.pathname === '/research-feeds/instagram-posts';
  if (!posts && url.pathname !== '/research-feeds/linkedin-jobs') {
    return;
  }
  const required = posts ? ['target'] : ['keywords', 'location'];
  const fields = url.searchParams;
  if (required.some((key) => !fields.get(key)?.trim()) || !['rss', 'json'].includes(fields.get('format') ?? 'rss')) {
    return;
  }
  for (const key of fields.keys()) {
    if (fields.getAll(key).length !== 1 || ![...required, 'channel', 'format'].includes(key)) {
      return;
    }
  }
  fields.set('format', 'json');
  fields.set('channel', 'grafana');
  return { url: url.toString(), posts };
}

interface Props {
  query: InfinityQuery;
  onChange: (value: InfinityQuery) => void;
  onRunQuery: () => void;
}

export function TensorustFeed({ query, onChange, onRunQuery }: Props) {
  if (
    query.type !== 'json' ||
    query.source !== 'url' ||
    query.format !== 'table' ||
    (query.parser !== 'backend' && query.parser !== 'simple') ||
    query.url_options?.method !== 'GET' ||
    query.url_options.headers?.length ||
    query.url_options.params?.length ||
    query.columns?.length ||
    query.root_selector ||
    query.filters?.length ||
    (query.parser === 'backend' && (query.filterExpression || query.summarizeExpression || query.computed_columns?.length)) ||
    (query.pagination_mode && query.pagination_mode !== 'none')
  ) {
    return null;
  }
  const feed = publicFeed(query.url);
  if (!feed) {
    return null;
  }

  const apply = (coverage: boolean) => {
    onChange({
      ...query,
      parser: 'backend',
      url: feed.url,
      root_selector: coverage ? '[sample_status]' : 'items',
      columns: (coverage ? status : itemColumns(feed.posts)).map((column) => ({ ...column })),
    });
    onRunQuery();
  };
  return (
    <EditorRow label="Tensorust feed">
      <Stack alignItems="center">
        <Button type="button" variant="secondary" size="sm" onClick={() => apply(false)}>
          {feed.posts ? 'Load post metrics' : 'Load job listings'}
        </Button>
        <Button type="button" variant="secondary" size="sm" onClick={() => apply(true)}>
          Load sample status
        </Button>
        <span>Run this public feed as JSON with the backend parser.</span>
      </Stack>
    </EditorRow>
  );
}
