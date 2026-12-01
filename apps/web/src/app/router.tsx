// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
import { lazy, Suspense, type ReactNode } from "react";
import { createBrowserRouter, createMemoryRouter, Navigate, type RouteObject } from "react-router";
import { LoadingState } from "@/components/ui/states";
import { LoginPage } from "@/features/auth/LoginPage";
import { SetupPage } from "@/features/auth/SetupPage";
import { RegisterPage } from "@/features/auth/RegisterPage";
import { DormitoriesPage } from "@/features/dormitories/DormitoriesPage";
import { MealPage } from "@/features/menus/MealPage";
import { TodayPage } from "@/features/menus/TodayPage";
import { WeekPage } from "@/features/menus/WeekPage";
import NotificationsPage from "@/features/notifications/NotificationsPage";
import { ProfilePage } from "@/features/profile/ProfilePage";
import { DormitoryLayout, HomeRedirect, NotFoundPage, PublicOnly, RequireAuth, Shell } from "./Layout";

const AdminLayout = lazy(() => import("@/features/admin/AdminLayout"));
const MenuEditorPage = lazy(() => import("@/features/admin/MenuEditorPage"));
const CategoriesPage = lazy(() => import("@/features/admin/CategoriesPage"));
const MembersPage = lazy(() => import("@/features/admin/MembersPage"));
const SettingsPage = lazy(() => import("@/features/admin/SettingsPage"));
const InvitationsPage = lazy(() => import("@/features/admin/InvitationsPage"));
const ReportsPage = lazy(() => import("@/features/admin/ReportsPage"));
const ApiKeysPage = lazy(() => import("@/features/admin/ApiKeysPage"));

const lazyPage = (node: ReactNode) => <Suspense fallback={<LoadingState />}>{node}</Suspense>;

export const routes: RouteObject[] = [
  {
    element: <Shell />,
    children: [
      { path: "login", element: <PublicOnly><LoginPage /></PublicOnly> },
      { path: "setup", element: <SetupPage /> },
      { path: "register", element: <PublicOnly><RegisterPage /></PublicOnly> },
      {
        element: <RequireAuth />,
        children: [
          { index: true, element: <HomeRedirect /> },
          { path: "dormitories", element: <DormitoriesPage /> },
          { path: "profile", element: <ProfilePage /> },
          { path: "notifications", element: <NotificationsPage /> },
          {
            path: "d/:dormitoryId",
            element: <DormitoryLayout />,
            children: [
              { index: true, element: <TodayPage /> },
              { path: "week", element: <WeekPage /> },
              { path: "meals/:mealId", element: <MealPage /> },
              {
                path: "admin",
                element: lazyPage(<AdminLayout />),
                children: [
                  { index: true, element: <Navigate to="menus" replace /> },
                  { path: "menus", element: lazyPage(<MenuEditorPage />) },
                  { path: "categories", element: lazyPage(<CategoriesPage />) },
                  { path: "members", element: lazyPage(<MembersPage />) },
                  { path: "settings", element: lazyPage(<SettingsPage />) },
                  { path: "reports", element: lazyPage(<ReportsPage />) },
                  { path: "invitations", element: lazyPage(<InvitationsPage />) },
                  { path: "api-keys", element: lazyPage(<ApiKeysPage />) },
                ],
              },
            ],
          },
        ],
      },
      { path: "*", element: <NotFoundPage /> },
    ],
  },
];

export type AppRouter = ReturnType<typeof createBrowserRouter>;

export function createAppRouter(): AppRouter {
  return createBrowserRouter(routes);
}

/** Router for tests. */
export function createTestRouter(initialPath: string) {
  return createMemoryRouter(routes, { initialEntries: [initialPath] });
}
