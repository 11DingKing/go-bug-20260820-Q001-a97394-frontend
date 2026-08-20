import { useCallback, useEffect, useState } from 'react';
import { useParams } from 'react-router-dom';
import {
  Alert,
  App,
  Button,
  Card,
  Descriptions,
  Space,
  Spin,
  Table,
  Tag,
  Typography,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import {
  ArrowLeftOutlined,
  ReloadOutlined,
  SafetyCertificateOutlined,
} from '@ant-design/icons';
import {
  reviewsApi,
  getApiErrorMessage,
  dossiersApi,
  summariesApi,
} from '../api/client';
import type {
  ConsistencyCheck,
  ReviewTask,
  Dossier,
  Summary,
} from '../types';
import ErrorResult from '../components/ErrorResult';
import PageHeader from '../components/PageHeader';
import StatusTag from '../components/StatusTag';

function formatEvidence(score: number | string, unit: string): string {
  return `${unit} ${String(score)}`;
}

export default function DossierDetailPage() {
  const { id = '' } = useParams<{ id: string }>();
  const { message } = App.useApp();

  const [dossier, setDossier] = useState<Dossier | null>(null);
  const [tasks, setTasks] = useState<ReviewTask[]>([]);
  const [summary, setSummary] = useState<Summary | null>(null);
  const [summaryError, setSummaryError] = useState<string | null>(null);

  const [loading, setLoading] = useState(false);
  const [tasksLoading, setTasksLoading] = useState(false);
  const [summaryLoading, setSummaryLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [checking, setChecking] = useState(false);
  const [checkResult, setCheckResult] = useState<ConsistencyCheck | null>(null);

  const fetchDossier = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await dossiersApi.get(id);
      setDossier(res.dossier);
    } catch (err) {
      setError(getApiErrorMessage(err, 'Failed to load dossier'));
    } finally {
      setLoading(false);
    }
  }, [id]);

  const fetchTasks = useCallback(async () => {
    setTasksLoading(true);
    try {
      const res = await reviewsApi.list({ page: 1, page_size: 200 });
      const filtered = (res.items ?? []).filter((t) => t.dossier_id === id);
      setTasks(filtered);
    } catch (err) {
      message.error(getApiErrorMessage(err, 'Failed to load review tasks'));
    } finally {
      setTasksLoading(false);
    }
  }, [id, message]);

  const fetchSummary = useCallback(async () => {
    setSummaryLoading(true);
    setSummaryError(null);
    try {
      const res = await summariesApi.get(id);
      setSummary(res.summary);
    } catch (err) {
      setSummary(null);
      setSummaryError(getApiErrorMessage(err, 'No summary available yet'));
    } finally {
      setSummaryLoading(false);
    }
  }, [id]);

  useEffect(() => {
    fetchDossier();
    fetchTasks();
    fetchSummary();
  }, [fetchDossier, fetchTasks, fetchSummary]);

  const handleCheck = async () => {
    setChecking(true);
    try {
      const res = await summariesApi.check(id);
      setCheckResult(res.check);
      if (res.check.consistent) {
        message.success('Consistency check passed.');
      } else {
        message.warning('Inconsistency detected; this dossier may be frozen.');
      }
    } catch (err) {
      message.error(getApiErrorMessage(err, 'Consistency check failed'));
    } finally {
      setChecking(false);
    }
  };

  if (loading) {
    return (
      <div style={{ textAlign: 'center', padding: 48 }}>
        <Spin tip="Loading dossier…" />
      </div>
    );
  }

  if (error || !dossier) {
    return <ErrorResult message={error ?? 'Dossier not found'} onRetry={fetchDossier} />;
  }

  const taskColumns: ColumnsType<ReviewTask> = [
    {
      title: 'Task ID',
      dataIndex: 'id',
      width: 180,
      render: (taskId: string) => <Typography.Text code>{taskId}</Typography.Text>,
    },
    { title: 'Competency', dataIndex: 'competency_code', width: 140 },
    { title: 'Assessor', dataIndex: 'assessor_name', ellipsis: true },
    {
      title: 'Status',
      dataIndex: 'status',
      width: 120,
      render: (status: string) => <StatusTag status={status} kind="review" />,
    },
    { title: 'Attempt', key: 'attempt', width: 100, render: (_, r) => `${r.attempt}/${r.max_attempts}` },
    { title: 'Upstream', dataIndex: 'last_upstream_id', width: 140, render: (v?: string) => v ?? '-' },
    {
      title: 'Assigned',
      dataIndex: 'assigned_at',
      width: 170,
      render: (v: string) => (v ? new Date(v).toLocaleString() : '-'),
    },
  ];

  return (
    <div>
      <PageHeader
        title={`Dossier ${dossier.id}`}
        subtitle={dossier.employer_name}
        extra={
          <Space>
            <Button href="/dossiers" icon={<ArrowLeftOutlined />}>
              Back
            </Button>
            <Button icon={<ReloadOutlined />} onClick={() => { fetchDossier(); fetchTasks(); fetchSummary(); }}>
              Refresh
            </Button>
          </Space>
        }
      />

      <Card style={{ marginBottom: 16 }}>
        <Descriptions column={{ xs: 1, sm: 2, lg: 3 }} size="small" bordered>
          <Descriptions.Item label="Status">
            <StatusTag status={dossier.status} kind="dossier" />
          </Descriptions.Item>
          <Descriptions.Item label="Employer ID">{dossier.employer_id}</Descriptions.Item>
          <Descriptions.Item label="Employer">{dossier.employer_name}</Descriptions.Item>
          <Descriptions.Item label="Candidate No">{dossier.candidate_no}</Descriptions.Item>
          <Descriptions.Item label="Candidate Name">{dossier.candidate_name}</Descriptions.Item>
          <Descriptions.Item label="Batch No">{dossier.campaign_code}</Descriptions.Item>
          <Descriptions.Item label="Category">{dossier.category}</Descriptions.Item>
          <Descriptions.Item label="Seniority Level">{dossier.seniority_level}</Descriptions.Item>
          <Descriptions.Item label="Review Round">{dossier.review_round}</Descriptions.Item>
          <Descriptions.Item label="Competency Codes">
            <Space size={[4, 4]} wrap>
              {dossier.competency_codes.map((c) => (
                <Tag key={c}>{c}</Tag>
              ))}
            </Space>
          </Descriptions.Item>
          <Descriptions.Item label="Base Evidence">
            {formatEvidence(dossier.base_evidence_weight, dossier.evidence.unit || 'CNY')}
          </Descriptions.Item>
          <Descriptions.Item label="Evidence Score">
            {dossier.evidence.is_duplicate ? (
              <Tag color="magenta">Duplicate — 0</Tag>
            ) : (
              formatEvidence(dossier.evidence.score, dossier.evidence.unit || 'CNY')
            )}
          </Descriptions.Item>
          <Descriptions.Item label="Created By">{dossier.audit.created_by}</Descriptions.Item>
          <Descriptions.Item label="Created At">
            {new Date(dossier.audit.created_at).toLocaleString()}
          </Descriptions.Item>
          <Descriptions.Item label="Notes">{dossier.notes || '-'}</Descriptions.Item>
        </Descriptions>
      </Card>

      <Card
        title="Summary"
        style={{ marginBottom: 16 }}
        extra={
          <Button
            icon={<SafetyCertificateOutlined />}
            loading={checking}
            onClick={handleCheck}
          >
            Run Consistency Check
          </Button>
        }
      >
        {summaryLoading ? (
          <Spin />
        ) : summary ? (
          <Descriptions column={{ xs: 1, sm: 2, lg: 3 }} size="small" bordered>
            <Descriptions.Item label="Status">
              <StatusTag status={summary.status} kind="summary" />
            </Descriptions.Item>
            <Descriptions.Item label="Overall Passed">
              {summary.overall_passed ? <Tag color="success">PASS</Tag> : <Tag color="error">FAIL</Tag>}
            </Descriptions.Item>
            <Descriptions.Item label="Version">{summary.version}</Descriptions.Item>
            <Descriptions.Item label="Competencies">{summary.competency_count}</Descriptions.Item>
            <Descriptions.Item label="Passed">{summary.passed_count}</Descriptions.Item>
            <Descriptions.Item label="Failed">{summary.failed_count}</Descriptions.Item>
            <Descriptions.Item label="Computed At">
              {new Date(summary.computed_at).toLocaleString()}
            </Descriptions.Item>
            {summary.frozen_reason ? (
              <Descriptions.Item label="Frozen Reason">{summary.frozen_reason}</Descriptions.Item>
            ) : null}
          </Descriptions>
        ) : (
          <Alert
            type="info"
            showIcon
            message="No summary computed yet"
            description={summaryError ?? 'The summary is derived once review results arrive.'}
          />
        )}

        {checkResult ? (
          <Alert
            style={{ marginTop: 12 }}
            type={checkResult.consistent ? 'success' : 'warning'}
            showIcon
            message={checkResult.consistent ? 'Consistency verified' : 'Inconsistency detected'}
            description={
              <>
                Details: {checkResult.detail_count} · Summary: {checkResult.summary_count}
                {checkResult.divergence_note ? ` · ${checkResult.divergence_note}` : ''}
                <br />
                Checked: {new Date(checkResult.checked_at).toLocaleString()}
              </>
            }
          />
        ) : null}
      </Card>

      <Card title="Review Tasks" extra={<Button size="small" onClick={fetchTasks}>Refresh</Button>}>
        <Table<ReviewTask>
          rowKey="id"
          columns={taskColumns}
          dataSource={tasks}
          loading={tasksLoading}
          size="small"
          scroll={{ x: 900 }}
          locale={{ emptyText: 'No review tasks for this dossier' }}
          pagination={false}
        />
      </Card>
    </div>
  );
}
