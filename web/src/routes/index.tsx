import { lazy, Suspense } from 'react';
import { Navigate, Route, Routes } from 'react-router-dom';
import { Spin } from 'antd';
import AppLayout from '../components/AppLayout';

// Route-level code splitting: each page is its own chunk so the initial
// download stays small. Components shared across pages (AppLayout) are
// imported eagerly.
const DashboardPage = lazy(() => import('../pages/DashboardPage'));
const DossiersPage = lazy(() => import('../pages/DossiersPage'));
const DossierDetailPage = lazy(() => import('../pages/DossierDetailPage'));
const ReviewsPage = lazy(() => import('../pages/ReviewsPage'));
const RulesPage = lazy(() => import('../pages/RulesPage'));
const AuditPage = lazy(() => import('../pages/AuditPage'));
const AppealsPage = lazy(() => import('../pages/AppealsPage'));

/** Central route configuration for the application. */
export default function AppRoutes() {
  return (
    <Routes>
      <Route path="/" element={<AppLayout />}>
        <Route
          index
          element={
            <Suspense fallback={<PageFallback />}>
              <DashboardPage />
            </Suspense>
          }
        />
        <Route
          path="dossiers"
          element={
            <Suspense fallback={<PageFallback />}>
              <DossiersPage />
            </Suspense>
          }
        />
        <Route
          path="dossiers/:id"
          element={
            <Suspense fallback={<PageFallback />}>
              <DossierDetailPage />
            </Suspense>
          }
        />
        <Route
          path="reviews"
          element={
            <Suspense fallback={<PageFallback />}>
              <ReviewsPage />
            </Suspense>
          }
        />
        <Route
          path="rules"
          element={
            <Suspense fallback={<PageFallback />}>
              <RulesPage />
            </Suspense>
          }
        />
        <Route
          path="appeals"
          element={
            <Suspense fallback={<PageFallback />}>
              <AppealsPage />
            </Suspense>
          }
        />
        <Route
          path="audit"
          element={
            <Suspense fallback={<PageFallback />}>
              <AuditPage />
            </Suspense>
          }
        />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  );
}

function PageFallback() {
  return (
    <div style={{ textAlign: 'center', padding: 48 }}>
      <Spin tip="Loading…" />
    </div>
  );
}
