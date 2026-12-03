# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.70'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.70/aviary_v1.0.70_darwin_arm64.tar.gz'
      sha256 'f3db4bc6fb7a34e34022b1154f4677c2ab0a0b29788464b120062cd2508ff38f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.70/aviary_v1.0.70_darwin_amd64.tar.gz'
      sha256 '3bf8ee12e5fd91c20a47cd2ea208e78a2956e0ecd2911992a2578652044b2afb'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.70/aviary_v1.0.70_linux_arm64.tar.gz'
      sha256 '73aa47d6b073ab99076010279d58c8c2093b30c9cf84edd9ac79d77fb2400f98'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.70/aviary_v1.0.70_linux_amd64.tar.gz'
      sha256 '6bb7fae378ba82f430e7c921ab355c7caafb9d0bf58ce6f649b799f6291a990e'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
