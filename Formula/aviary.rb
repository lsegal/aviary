# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.181'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.181/aviary_v1.0.181_darwin_arm64.tar.gz'
      sha256 '4348f1b7a5462e90d4369d3ef5dcfe5e0c67c59e47097235f5a1ba475254b5c2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.181/aviary_v1.0.181_darwin_amd64.tar.gz'
      sha256 'fa98710cd1c6b8c10ebc643f16895af1ef7c1a15d33bf164a50ebd463e926720'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.181/aviary_v1.0.181_linux_arm64.tar.gz'
      sha256 '5f6c400354d5b011aeab3a3ec2e70f077872d7b6a6d9808c4ac69890c35cbbdb'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.181/aviary_v1.0.181_linux_amd64.tar.gz'
      sha256 '73ff9e760a4b0c2d2449fbbeef1a5cceca22d4331860c4d5a8995a66eb274b34'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
