import React from 'react';
import { fireEvent, render } from '@testing-library/react';
import { TensorustFeed } from './TensorustFeed';
import type { InfinityQuery } from '@/types';

const origin = 'https://tools.tensorust.com/research-feeds/';
const sample: InfinityQuery = {
  refId: 'A',
  type: 'json',
  source: 'url',
  format: 'table',
  parser: 'backend',
  url: origin + 'instagram-posts?target=nasa',
  url_options: { method: 'GET' },
  columns: [],
  root_selector: '',
};

function setup(query: InfinityQuery) {
  const onChange = jest.fn();
  const onRunQuery = jest.fn();
  return { ...render(<TensorustFeed query={query} onChange={onChange} onRunQuery={onRunQuery} />), onChange, onRunQuery };
}

it('runs only the selected post query and preserves its identity', () => {
  const { getByText, onChange, onRunQuery } = setup(sample);
  expect(onRunQuery).not.toHaveBeenCalled();
  expect(onChange).not.toHaveBeenCalled();
  fireEvent.click(getByText('Load post metrics'));
  expect(onRunQuery).toHaveBeenCalledTimes(1);
  const next = onChange.mock.calls[0][0];
  expect(next).toMatchObject({ refId: 'A', parser: 'backend', root_selector: 'items', url: sample.url + '&format=json&channel=grafana' });
  expect(next.columns).toContainEqual({ selector: 'comments', type: 'number', text: 'Comments' });
  expect(sample.columns).toHaveLength(0);
});

it('keeps search encoding and models pay as text', () => {
  const { getByText, onChange } = setup({ ...sample, url: origin + 'linkedin-jobs?keywords=C%2B%2B&location=New+York&format=rss' });
  fireEvent.click(getByText('Load job listings'));
  const next = onChange.mock.calls[0][0];
  expect(next.url).toBe(origin + 'linkedin-jobs?keywords=C%2B%2B&location=New+York&format=json&channel=grafana');
  expect(next.columns).toContainEqual({ selector: 'salary', text: 'Disclosed pay', type: 'string' });
});

it('selects a status row independently of the visible items', () => {
  const { getByText, onChange } = setup(sample);
  fireEvent.click(getByText('Load sample status'));
  expect(onChange.mock.calls[0][0].root_selector).toBe('[sample_status]');
});

it.each(['https://example.org/', origin + 'linkedin-jobs?keywords=dev', sample.url + '#private', sample.url + '&target=other', sample.url + '&token=x'])('leaves %s alone', (url) => {
  expect(setup({ ...sample, url }).container).toBeEmptyDOMElement();
});

it('leaves an existing selector alone', () => {
  expect(setup({ ...sample, root_selector: 'custom' }).container).toBeEmptyDOMElement();
});
