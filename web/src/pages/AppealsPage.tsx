import { useCallback, useEffect, useState } from 'react';
import { App, Button, Empty, Form, Input, Modal, Select, Space, Table, Typography } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { FileSearchOutlined, ReloadOutlined } from '@ant-design/icons';
import { appealsApi, getApiErrorMessage } from '../api/client';
import type { Appeal, AppealStatus } from '../types';
import ErrorResult from '../components/ErrorResult';
import PageHeader from '../components/PageHeader';
import StatusTag from '../components/StatusTag';

type DecisionForm = {
  actor_id: string;
  target: 'evidence_requested' | 'upheld' | 'retest_ordered';
  reason: string;
};

const STATUS_OPTIONS = [
  '', 'submitted', 'evidence_requested', 'reviewing', 'upheld', 'retest_ordered', 'closed', 'withdrawn',
].map((value) => ({ label: value || 'All statuses', value }));

export default function AppealsPage() {
  const { message } = App.useApp();
  const [items, setItems] = useState<Appeal[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [status, setStatus] = useState('');
  const [dossierID, setDossierID] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [selected, setSelected] = useState<Appeal | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [form] = Form.useForm<DecisionForm>();

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const response = await appealsApi.list({ page, page_size: pageSize, status, dossier_id: dossierID || undefined });
      setItems((response.items ?? []).filter((item) => !status || item.status === status));
      setTotal(response.total ?? 0);
    } catch (err) {
      setError(getApiErrorMessage(err, 'Failed to load appeals'));
    } finally {
      setLoading(false);
    }
  }, [dossierID, page, pageSize, status]);

  useEffect(() => { void load(); }, [load]);

  const submitDecision = async (values: DecisionForm) => {
    if (!selected) return;
    setSubmitting(true);
    try {
      if (values.target === 'evidence_requested') {
        await appealsApi.requestEvidence(selected.id, selected.version, values.reason, values.actor_id);
      } else {
        await appealsApi.decide(selected.id, selected.version, values.target, values.reason, values.actor_id);
      }
      message.success('Appeal state updated');
      setSelected(null);
      form.resetFields();
      await load();
    } catch (err) {
      message.error(getApiErrorMessage(err, 'Appeal update failed'));
    } finally {
      setSubmitting(false);
    }
  };

  const columns: ColumnsType<Appeal> = [
    { title: 'Appeal', dataIndex: 'id', width: 180, render: (value: string) => <Typography.Text code>{value}</Typography.Text> },
    { title: 'Dossier', dataIndex: 'dossier_id', width: 170 },
    { title: 'Candidate', dataIndex: 'candidate_id', width: 150 },
    { title: 'Competency', dataIndex: 'competency_code', width: 150 },
    { title: 'Reason', dataIndex: 'reason', ellipsis: true },
    { title: 'Status', dataIndex: 'status', width: 150, render: (value: AppealStatus) => <StatusTag status={value} kind="review" /> },
    { title: 'Deadline', dataIndex: 'deadline', width: 180, render: (value: string) => new Date(value).toLocaleString() },
    { title: 'Version', dataIndex: 'version', width: 80 },
    {
      title: 'Action', key: 'action', width: 120,
      render: (_, record) => (
        <Button icon={<FileSearchOutlined />} size="small" disabled={!['submitted', 'evidence_requested', 'reviewing'].includes(record.status)} onClick={() => setSelected(record)}>
          Review
        </Button>
      ),
    },
  ];

  return (
    <div>
      <PageHeader title="Appeal Review" subtitle="Evidence requests, industry decisions, and retest links" extra={<Button icon={<ReloadOutlined />} loading={loading} onClick={load}>Refresh</Button>} />
      <Space wrap style={{ marginBottom: 16 }}>
        <Input.Search placeholder="Dossier ID" allowClear style={{ width: 240 }} onSearch={(value) => { setDossierID(value); setPage(1); }} />
        <Select value={status} options={STATUS_OPTIONS} style={{ width: 190 }} onChange={(value) => { setStatus(value); setPage(1); }} />
      </Space>
      {error ? <ErrorResult message={error} onRetry={load} /> : (
        <Table<Appeal> rowKey="id" columns={columns} dataSource={items} loading={loading} locale={{ emptyText: <Empty description="No appeals found" /> }} scroll={{ x: 1250 }} pagination={{ current: page, pageSize, total, showSizeChanger: true, onChange: (next, size) => { setPage(next); setPageSize(size); } }} />
      )}
      <Modal title="Review appeal" open={selected !== null} confirmLoading={submitting} onCancel={() => setSelected(null)} onOk={() => form.submit()} destroyOnClose>
        <Form form={form} layout="vertical" onFinish={submitDecision} initialValues={{ target: 'evidence_requested' }}>
          <Form.Item label="Reviewer ID" name="actor_id" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item label="Decision" name="target" rules={[{ required: true }]}>
            <Select options={[{ label: 'Request evidence', value: 'evidence_requested' }, { label: 'Uphold conclusion', value: 'upheld' }, { label: 'Order retest', value: 'retest_ordered' }]} />
          </Form.Item>
          <Form.Item label="Reason" name="reason" rules={[{ required: true, min: 5 }]}><Input.TextArea rows={4} /></Form.Item>
        </Form>
      </Modal>
    </div>
  );
}
