# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.217'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.217/aviary_v1.0.217_darwin_arm64.tar.gz'
      sha256 'aed4cf5b23e5f635ae8b459d1b31a52958eb14848fa20d356b79f41ce4ab5f02'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.217/aviary_v1.0.217_darwin_amd64.tar.gz'
      sha256 '30268851bd409726fc745a7ceb2f5062f4469a2ef96d2e42fe5a3d59295a427a'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.217/aviary_v1.0.217_linux_arm64.tar.gz'
      sha256 'ef32b44fa7f3e4256c3a37b3ad020bc3b12d829720ee13311fe6c3433a65751f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.217/aviary_v1.0.217_linux_amd64.tar.gz'
      sha256 '3acc674d329351fb98174ec0fe3945723e9cde5f7586c516c990734360689d89'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
