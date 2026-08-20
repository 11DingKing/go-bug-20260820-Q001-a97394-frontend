import { useState } from 'react';
import {
  App,
  Form,
  Input,
  Modal,
  Select,
  Typography,
} from 'antd';
import type { CreateDossierRequest, JobFamily, SeniorityLevel } from '../types';
import { getApiErrorMessage, dossiersApi } from '../api/client';

const CATEGORY_OPTIONS: { label: string; value: JobFamily }[] = [
  { label: 'Agent Engineering', value: 'agent_engineering' },
  { label: 'Model Engineering', value: 'model_engineering' },
  { label: 'Machine Vision', value: 'machine_vision' },
  { label: 'Data Analysis', value: 'data_analysis' },
];

const RISK_OPTIONS: { label: string; value: SeniorityLevel }[] = [
  { label: 'Low (1)', value: 1 },
  { label: 'Medium (2)', value: 2 },
  { label: 'High (3)', value: 3 },
];

interface CreateDossierModalProps {
  open: boolean;
  onClose: () => void;
  onSuccess: () => void;
}

/**
 * Modal form for creating a capability dossier. Provides field
 * validation and explicit submit feedback (success / duplicate / error).
 */
export default function CreateDossierModal({
  open,
  onClose,
  onSuccess,
}: CreateDossierModalProps) {
  const [form] = Form.useForm<CreateDossierRequest>();
  const [submitting, setSubmitting] = useState(false);
  const { message } = App.useApp();

  const handleFinish = async (values: CreateDossierRequest) => {
    setSubmitting(true);
    try {
      const res = await dossiersApi.create(values);
      if (res.is_duplicate) {
        message.warning(
          `Duplicate dossier detected. Returned original ${res.dossier.id}.`,
        );
      } else {
        message.success(`Dossier ${res.dossier.id} created.`);
      }
      form.resetFields();
      onSuccess();
      onClose();
    } catch (err) {
      message.error(getApiErrorMessage(err, 'Failed to create dossier'));
    } finally {
      setSubmitting(false);
    }
  };

  const handleCancel = () => {
    form.resetFields();
    onClose();
  };

  return (
    <Modal
      title="Create Dossier"
      open={open}
      onCancel={handleCancel}
      onOk={() => form.submit()}
      okText="Submit"
      confirmLoading={submitting}
      destroyOnClose
      width={640}
    >
      <Form
        form={form}
        layout="vertical"
        onFinish={handleFinish}
        initialValues={{ seniority_level: 1 as SeniorityLevel, category: 'agent_engineering' as JobFamily }}
        preserve={false}
      >
        <Form.Item
          name="employer_id"
          label="Employer ID"
          rules={[{ required: true, message: 'Employer ID is required' }]}
        >
          <Input placeholder="e.g. ent_001" />
        </Form.Item>
        <Form.Item
          name="employer_name"
          label="Employer Name"
          rules={[{ required: true, message: 'Employer name is required' }]}
        >
          <Input placeholder="Employer legal name" />
        </Form.Item>
        <Form.Item
          name="candidate_no"
          label="Candidate No"
          rules={[{ required: true, message: 'Candidate number is required' }]}
        >
          <Input placeholder="Candidate number" />
        </Form.Item>
        <Form.Item
          name="candidate_name"
          label="Candidate Name"
          rules={[{ required: true, message: 'Candidate name is required' }]}
        >
          <Input placeholder="Candidate name" />
        </Form.Item>
        <Form.Item
          name="category"
          label="Category"
          rules={[{ required: true, message: 'Category is required' }]}
        >
          <Select options={CATEGORY_OPTIONS} />
        </Form.Item>
        <Form.Item
          name="seniority_level"
          label="Seniority Level"
          rules={[{ required: true, message: 'Seniority level is required' }]}
        >
          <Select options={RISK_OPTIONS} />
        </Form.Item>
        <Form.Item
          name="competency_codes"
          label="Competency Codes"
          rules={[
            { required: true, message: 'At least one competency is required' },
            {
              validator: (_, value: string[]) =>
                value && value.length > 0
                  ? Promise.resolve()
                  : Promise.reject(new Error('At least one competency is required')),
            },
          ]}
          tooltip="Press Enter to add each competency code, e.g. GB 9706.1"
        >
          <Select
            mode="tags"
            placeholder="Add competency codes"
            tokenSeparators={[',', ' ']}
          />
        </Form.Item>
        <Form.Item
          name="campaign_code"
          label="Batch No"
          rules={[{ required: true, message: 'Batch number is required' }]}
        >
          <Input placeholder="Production batch number" />
        </Form.Item>
        <Form.Item name="notes" label="Notes">
          <Input.TextArea rows={2} placeholder="Optional notes" />
        </Form.Item>
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          The same candidate and campaign is treated as an idempotent duplicate and returns
          the original dossier without a new evidence.
        </Typography.Text>
      </Form>
    </Modal>
  );
}
