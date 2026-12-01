import { useEffect } from "react";
import { createBrowserRouter, RouterProvider } from "react-router-dom";
import InterviewRoom from "./pages/InterviewRoom.jsx";
import LandingPage from "./pages/LandingPage.jsx";
import Layout from "./Layout.jsx";
import Jobs from "./pages/Jobs.jsx";
import { ThemeProvider } from "./contexts/ThemeContext.jsx";
import Register from "./pages/Register.jsx";
import { AuthProvider } from "./contexts/AuthContext.jsx";
import ProtectedRoute from "./ProtectedRoute.jsx";
import FeedbackPage from "./pages/FeedbackPage.jsx";
import ProfilePage from "./pages/ProfilePage.jsx";
import CompanyRoute from "./CompanyRoute.jsx";
import Company from "./pages/Company.jsx";
import CreateJob from "./pages/CreateJob.jsx";
import JobKnowledgeBase from "./pages/JobKnowledgeBase.jsx";
import { BACKEND_BASE_URL, LLM_API_BASE_URL } from "./constants.js";

let healthChecksStarted = false;

const router = createBrowserRouter([
  {
    element: <Layout />,
    children: [
      { path: "/", element: <LandingPage /> },
      { path: "/register", element: <Register /> },
      { path: "/job", element: <Jobs /> },
      { path: "/feedback/:id", element: <FeedbackPage /> },
      { path: "/profile/:username", element: <ProfilePage /> },
      {
        path: "/company",
        element: (
          <CompanyRoute>
            <Company />
          </CompanyRoute>
        )
      },
      {
        path: "/company/kb/:id",
        element: (
          <CompanyRoute>
            <JobKnowledgeBase />
          </CompanyRoute>
        )
      },
      {
        path: "/job/create", element: (
          <CompanyRoute>
            <CreateJob />
          </CompanyRoute>
        )
      }
    ],
  },
  {
    path: "/interview/:id",
    element: (
      <ProtectedRoute>
        <InterviewRoom />
      </ProtectedRoute>
    ),
  },
]);

function App() {
  useEffect(() => {
    if (healthChecksStarted) return;
    healthChecksStarted = true;

    const healthCheckUrls = [
      `${BACKEND_BASE_URL}/healthz`,
      LLM_API_BASE_URL ? `${LLM_API_BASE_URL}/health` : null,
    ];

    healthCheckUrls.filter(Boolean).forEach((url) => {
      // The response is opaque; the request itself wakes the cross-origin service.
      void fetch(url, { method: "GET", mode: "no-cors", cache: "no-store" }).catch(() => {});
    });
  }, []);

  return (
    <AuthProvider>
      <ThemeProvider>
        <RouterProvider router={router} />
      </ThemeProvider>
    </AuthProvider>
  );
}

export default App;
