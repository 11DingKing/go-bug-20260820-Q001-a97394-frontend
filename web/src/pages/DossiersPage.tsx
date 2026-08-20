import { useCallback, useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { App, Button, Input, Select, Space, Table, Tag } from "antd";
import type { ColumnsType } from 'antd/es/table';
import { PlusOutlined, ReloadOutlined } from "@ant-design/icons";
import {
  getApiErrorMessage,
  dossiersApi,
} from '../api/client';
import type { Dossier } from '../types';
import CreateDossierModal from '../components/CreateDossierModal';
import ErrorResult from '../components/ErrorResult';
import PageHeader from '../components/PageHeader';
import StatusTag from '../components/StatusTag';

const STATUS_OPTIONS = [
  { label: 'All', value: '' },
  { label: 'Draft', value: 'draft' },
  { label: 'Pending', value: 'pending' },
  { label: 'Reviewed', value: 'reviewed' },
  { label: 'Assessment', value: 'assessing' },
  { label: 'Review', value: 'review' },
  { label: 'Completed', value: 'completed' },
  { label: 'Rejected', value: 'rejected' },
  { label: 'Frozen', value: 'frozen' },
  { label: 'Cancelled', value: 'cancelled' },
];

function formatEvidence(score: number | string, unit: string): string {
  return `${unit} ${String(score)}`;
}

export default function DossiersPage() {
  const navigate = useNavigate();
  const { message, modal } = App.useApp();
  const [data, setData] = useState<Dossier[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [status, setStatus] = useState('');
  const [employer, setEmployer] = useState('');

  const [createOpen, setCreateOpen] = useState(false);
  const [actingId, setActingId] = useState<string | null>(null);

  const fetchData = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await dossiersApi.list({ page, page_size: pageSize, status, employer });
      setData(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setError(getApiErrorMessage(err, 'Failed to load dossiers'));
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, status, employer]);

  useEffect(() => {
    fetchData();
  }, [fetchData]);

  const handleCancel = (record: Dossier) => {
    modal.confirm({
      title: `Cancel dossier ${record.id}?`,
      content: 'This will stop further processing for this dossier.',
      okText: 'Cancel dossier',
      okType: 'danger',
      cancelText: 'Close',
      onOk: async () => {
        setActingId(record.id);
        try {
          await dossiersApi.cancel(record.id);
          message.success(`Dossier ${record.id} cancelled.`);
          fetchData();
        } catch (err) {
          message.error(getApiErrorMessage(err, 'Cancel failed'));
        } finally {
          setActingId(null);
        }
      },
    });
  };

  const handleReview = (record: Dossier) => {
    modal.confirm({
      title: `Review dossier ${record.id}?`,
      content: 'This will create review tasks for each applicable assessor.',
      okText: 'Review',
      onOk: async () => {
        setActingId(record.id);
        try {
          const res = await dossiersApi.review(record.id);
          message.success(`Reviewed: ${res.count} task(s) created.`);
          fetchData();
        } catch (err) {
          message.error(getApiErrorMessage(err, 'Review failed'));
        } finally {
          setActingId(null);
        }
      },
    });
  };

  const columns: ColumnsType<Dossier> = [
    {
      title: 'ID',
      dataIndex: 'id',
      width: 180,
      render: (id: string) => (
        <Button type="link" size="small" style={{ padding: 0 }} onClick={() => navigate(`/dossiers/${id}`)}>
          {id}
        </Button>
      ),
      sorter: false,
    },
    { title: 'Employer', dataIndex: 'employer_name', ellipsis: true, width: 180 },
    { title: 'Candidate No', dataIndex: 'candidate_no', width: 140 },
    { title: 'Batch No', dataIndex: 'campaign_code', width: 140 },
    {
      title: 'Status',
      dataIndex: 'status',
      width: 120,
      render: (status: string) => <StatusTag status={status} kind="dossier" />,
    },
    {
      title: 'Evidence',
      key: 'evidence',
      width: 130,
      render: (_, record) =>
        record.evidence
          ? formatEvidence(record.evidence.score, record.evidence.unit || 'CNY')
          : '-',
    },
    {
      title: 'Duplicate',
      dataIndex: ['evidence', 'is_duplicate'],
      width: 100,
      render: (dup?: boolean) =>
        dup ? <Tag color="magenta">Yes</Tag> : <Tag>No</Tag>,
    },
    {
      title: 'Actions',
      key: 'actions',
      width: 180,
      render: (_, record) => (
        <Space size="small">
          <Button
            size="small"
            danger
            loading={actingId === record.id}
            disabled={record.status === 'cancelled' || record.status === 'completed'}
            onClick={() => handleCancel(record)}
          >
            Cancel
          </Button>
          <Button
            size="small"
            type="primary"
            loading={actingId === record.id}
            disabled={
              record.status === 'reviewed' ||
              record.status === 'assessing' ||
              record.status === 'completed' ||
              record.status === 'cancelled'
            }
            onClick={() => handleReview(record)}
          >
            Review
          </Button>
        </Space>
      ),
    },
  ];

  return (
    <div>
      <PageHeader
        title="Dossiers"
        subtitle="Capability dossiers with server-side pagination"
        extra={
          <Space wrap>
            <Button icon={<ReloadOutlined />} onClick={fetchData} loading={loading}>
              Refresh
            </Button>
            <Button
              type="primary"
              icon={<PlusOutlined />}
              onClick={() => setCreateOpen(true)}
            >
              Create Dossier
            </Button>
          </Space>
        }
      />

      <Space style={{ marginBottom: 16 }} size="middle" wrap>
        <Select
          style={{ width: 180 }}
          value={status}
          onChange={(v) => {
            setStatus(v);
            setPage(1);
          }}
          options={STATUS_OPTIONS}
          placeholder="Filter by status"
        />
        <Input.Search
          style={{ width: 260 }}
          placeholder="Filter by employer"
          allowClear
          enterButton
          onSearch={(v) => {
            setEmployer(v);
            setPage(1);
          }}
        />
      </Space>

      {error ? (
        <ErrorResult message={error} onRetry={fetchData} />
      ) : (
        <Table<Dossier>
          rowKey="id"
          columns={columns}
          dataSource={data}
          loading={loading}
          size="middle"
          scroll={{ x: 1100 }}
          locale={{ emptyText: 'No dossiers found' }}
          pagination={{
            current: page,
            pageSize,
            total,
            showSizeChanger: true,
            showQuickJumper: true,
            showTotal: (t) => `Total ${t} dossiers`,
            onChange: (p, ps) => {
              setPage(p);
              setPageSize(ps);
            },
          }}
        />
      )}

      <CreateDossierModal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        onSuccess={() => {
          setPage(1);
          fetchData();
        }}
      />
    </div>
  );
}
