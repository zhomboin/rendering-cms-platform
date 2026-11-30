import { lazy, Suspense } from 'react';
import { Spin } from 'antd';
import { BrowserRouter, Navigate, Outlet, Route, Routes, useLocation } from 'react-router-dom';
import AdminLayout from '../layouts/AdminLayout';

const AssetsPage = lazy(() => import('../pages/assets/AssetsPage'));
const AlbumPhotosPage = lazy(() => import('../pages/albums/AlbumPhotosPage'));
const AlbumEditPage = lazy(() => import('../pages/albums/AlbumEditPage'));
const AlbumsPage = lazy(() => import('../pages/albums/AlbumsPage'));
const ArticleEditorPage = lazy(() => import('../pages/articles/ArticleEditorPage'));
const ArticleListPage = lazy(() => import('../pages/articles/ArticleListPage'));
const ArticleReadingPage = lazy(() => import('../pages/articles/ArticleReadingPage'));
const DashboardPage = lazy(() => import('../pages/dashboard/DashboardPage'));
const LoginPage = lazy(() => import('../pages/auth/LoginPage'));
const PostBridgePage = lazy(() => import('../pages/postbridge/PostBridgePage'));
const McpPage = lazy(() => import('../pages/mcp/McpPage'));

function RouteFallback() {
  return (
    <div style={{ minHeight: 240, display: 'grid', placeItems: 'center' }}>
      <Spin />
    </div>
  );
}

function RequireSession({ authenticated }: { authenticated: boolean }) {
  const location = useLocation();
  return authenticated ? (
    <Outlet />
  ) : (
    <Navigate to="/admin/login" replace state={{ from: location }} />
  );
}

export function AppRoutes({ authenticated }: { authenticated: boolean }) {
  return (
    <BrowserRouter>
      <Suspense fallback={<RouteFallback />}>
        <Routes>
          <Route index element={<Navigate to="/admin" replace />} />
          <Route path="/admin/login" element={<LoginPage />} />
          <Route element={<RequireSession authenticated={authenticated} />}>
            <Route path="/admin/articles/:id/read" element={<ArticleReadingPage />} />
            <Route path="/admin" element={<AdminLayout />}>
              <Route index element={<DashboardPage />} />
              <Route path="articles" element={<ArticleListPage />} />
              <Route path="articles/new" element={<ArticleEditorPage />} />
              <Route path="articles/:id/edit" element={<ArticleEditorPage />} />
              <Route path="postbridge" element={<PostBridgePage />} />
              <Route path="mcp" element={<McpPage />} />
              <Route path="assets" element={<AssetsPage />} />
              <Route path="albums" element={<AlbumsPage />} />
              <Route path="albums/new" element={<AlbumEditPage />} />
              <Route path="albums/:id/photos" element={<AlbumPhotosPage />} />
              <Route path="albums/:id/edit" element={<AlbumEditPage />} />
            </Route>
          </Route>
        </Routes>
      </Suspense>
    </BrowserRouter>
  );
}
