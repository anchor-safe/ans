import { useEffect, type ReactElement } from 'react'
import { BrowserRouter, Navigate, Route, Routes, useNavigate } from 'react-router-dom'
import { setUnauthorizedHandler } from './api'
import { appBasename } from './base'
import { isAuthenticated } from './auth'
import Layout from './components/Layout'
import RoutePreloader from './components/RoutePreloader'
import RouteProgress from './components/RouteProgress'
import RequireAdmin from './components/RequireAdmin'
import Access from './pages/Access'
import Audit from './pages/Audit'
import Environment from './pages/Environment'
import Backups from './pages/Backups'
import Operations from './pages/Operations'
import Login from './pages/Login'
import Password from './pages/Password'
import Project from './pages/Project'
import Projects from './pages/Projects'

function UnauthorizedBridge() {
  const navigate = useNavigate()
  useEffect(() => {
    setUnauthorizedHandler(() => navigate('/login', { replace: true }))
    return () => setUnauthorizedHandler(null)
  }, [navigate])
  return null
}

function RequireAuth({ children }: { children: ReactElement }) {
  return isAuthenticated() ? children : <Navigate to="/login" replace />
}

export default function App() {
  return (
    <BrowserRouter basename={appBasename()}>
      <RouteProgress />
      <RoutePreloader />
      <UnauthorizedBridge />
      <Routes>
        <Route path="/login" element={<Login />} />
        <Route
          path="/password"
          element={
            <RequireAuth>
              <Password />
            </RequireAuth>
          }
        />
        <Route
          element={
            <RequireAuth>
              <Layout />
            </RequireAuth>
          }
        >
          <Route path="/" element={<Navigate to="/projects" replace />} />
          <Route path="/projects" element={<Projects />} />
          <Route path="/projects/:project" element={<Project />} />
          <Route path="/projects/:project/envs/:env" element={<Environment />} />
          <Route path="/projects/:project/envs/:env/secrets/:secret" element={<Environment />} />
          <Route
            path="/access"
            element={
              <RequireAdmin>
                <Access />
              </RequireAdmin>
            }
          />
          <Route
            path="/audit"
            element={
              <RequireAdmin>
                <Audit />
              </RequireAdmin>
            }
          />
          <Route
            path="/backups"
            element={
              <RequireAdmin>
                <Backups />
              </RequireAdmin>
            }
          />
          <Route
            path="/operations"
            element={
              <RequireAdmin>
                <Operations />
              </RequireAdmin>
            }
          />
        </Route>
        <Route path="*" element={<Navigate to="/projects" replace />} />
      </Routes>
    </BrowserRouter>
  )
}
