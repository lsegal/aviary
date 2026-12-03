# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.71'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.71/aviary_v1.0.71_darwin_arm64.tar.gz'
      sha256 '54ebca98296b8b8f0cf3eacbed1496bee41307b30d62485a9920e9b4ac83b6e9'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.71/aviary_v1.0.71_darwin_amd64.tar.gz'
      sha256 'b64dc04c5a8fb4c1895fd65c3d92c56ec4022322426bf03ecfa020f3b5494dd6'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.71/aviary_v1.0.71_linux_arm64.tar.gz'
      sha256 'de1850028eb4a81be4ace00e857fb4b2509fc290b78da5ce64bf0d0ef07df04c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.71/aviary_v1.0.71_linux_amd64.tar.gz'
      sha256 '799bd4a4726ab9dd6c9c53fac9d6aeaeb062a17e4eca8b17814014588929b70d'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
