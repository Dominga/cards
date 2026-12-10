import {
  AppShell as MantineAppShell,
  Avatar,
  Burger,
  Center,
  Group,
  Loader,
  Menu,
  NavLink,
  Text,
  UnstyledButton,
} from '@mantine/core';
import { useDisclosure } from '@mantine/hooks';
import {
  IconCalendar,
  IconChevronDown,
  IconLayoutBoard,
  IconLogout,
  IconUser,
  IconUsers,
} from '@tabler/icons-react';
import { Suspense, type ReactNode } from 'react';
import { NavLink as RouterNavLink, Outlet, useLocation, useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';

import { useLogout, useSession } from '@/shared/api/queries';
import { initials } from '@/shared/lib/name';
import { leaveFor } from '@/shared/lib/navigation';

import classes from './AppShell.module.css';

/** Frame of the signed-in area: header, navigation and the current page. */
export function AppShell() {
  const [opened, { toggle, close }] = useDisclosure(false);
  const { t } = useTranslation();
  const { user } = useSession();

  return (
    <MantineAppShell
      header={{ height: 56 }}
      navbar={{ width: 220, breakpoint: 'sm', collapsed: { mobile: !opened } }}
      padding="md"
    >
      <MantineAppShell.Header className="safe-top">
        <Group h="100%" px="md" justify="space-between" wrap="nowrap">
          <Group gap="sm" wrap="nowrap">
            <Burger opened={opened} onClick={toggle} hiddenFrom="sm" size="sm" aria-label={t('nav.menu')} />
            <Text fw={600} size="lg" className={classes.brand}>
              {t('app.name')}
            </Text>
          </Group>
          {user && <AccountMenu name={user.display_name || user.username} isAdmin={user.is_admin} />}
        </Group>
      </MantineAppShell.Header>

      <MantineAppShell.Navbar className="safe-x">
        <MantineAppShell.Section grow p="sm">
          <NavItem to="/" icon={<IconLayoutBoard stroke={1.6} />} label={t('nav.boards')} onClick={close} />
          <NavItem to="/calendar" icon={<IconCalendar stroke={1.6} />} label={t('nav.calendar')} onClick={close} />
          <NavItem to="/profile" icon={<IconUser stroke={1.6} />} label={t('nav.profile')} onClick={close} />
          {user?.is_admin && (
            <NavItem to="/admin/users" icon={<IconUsers stroke={1.6} />} label={t('nav.users')} onClick={close} />
          )}
        </MantineAppShell.Section>
      </MantineAppShell.Navbar>

      <MantineAppShell.Main>
        {/* A page that comes in a piece of its own is awaited here, inside its frame. */}
        <Suspense fallback={<PageLoader />}>
          <Outlet />
        </Suspense>
      </MantineAppShell.Main>
    </MantineAppShell>
  );
}

/** Shown in place of a page while its piece of the app is on its way. */
function PageLoader() {
  const { t } = useTranslation();
  return (
    <Center py={80}>
      <Loader size="sm" aria-label={t('common.loading')} />
    </Center>
  );
}

type NavItemProps = {
  to: string;
  icon: ReactNode;
  label: string;
  onClick: () => void;
};

/** A navigation entry; "/" is active only for itself, the rest also for their sub-pages. */
function NavItem({ to, icon, label, onClick }: NavItemProps) {
  const { pathname } = useLocation();
  const active = to === '/' ? pathname === '/' : pathname === to || pathname.startsWith(`${to}/`);

  return (
    <NavLink
      component={RouterNavLink}
      to={to}
      label={label}
      leftSection={icon}
      active={active}
      onClick={onClick}
      variant="subtle"
      mb={4}
    />
  );
}

type AccountMenuProps = {
  name: string;
  isAdmin: boolean;
};

/** The signed-in user at the right of the header: profile, users, sign out. */
function AccountMenu({ name, isAdmin }: AccountMenuProps) {
  const { t } = useTranslation();
  const logout = useLogout();
  const navigate = useNavigate();

  // Signing out loads the login page afresh even when the request failed: the
  // next page load shows whether the session is still alive, nothing of the user
  // who left stays in memory, and the next person starts from the boards.
  const onLogout = async () => {
    try {
      await logout.mutateAsync();
    } catch {
      // Left for the next page load to sort out.
    }
    leaveFor('/login');
  };

  return (
    <Menu position="bottom-end" withinPortal>
      <Menu.Target>
        <UnstyledButton aria-label={t('nav.accountMenu')}>
          <Group gap="xs" wrap="nowrap">
            <Avatar size="sm" color="blue">
              {initials(name)}
            </Avatar>
            <Text size="sm" visibleFrom="sm">
              {name}
            </Text>
            <IconChevronDown size={14} />
          </Group>
        </UnstyledButton>
      </Menu.Target>
      <Menu.Dropdown>
        <Menu.Label>
          {name}
          {isAdmin ? ` · ${t('shell.roleAdmin')}` : ''}
        </Menu.Label>
        <Menu.Item leftSection={<IconUser stroke={1.8} size={16} />} onClick={() => navigate('/profile')}>
          {t('nav.profile')}
        </Menu.Item>
        {isAdmin && (
          <Menu.Item leftSection={<IconUsers stroke={1.8} size={16} />} onClick={() => navigate('/admin/users')}>
            {t('nav.users')}
          </Menu.Item>
        )}
        <Menu.Divider />
        <Menu.Item leftSection={<IconLogout stroke={1.8} size={16} />} onClick={() => void onLogout()}>
          {t('nav.logout')}
        </Menu.Item>
      </Menu.Dropdown>
    </Menu>
  );
}
