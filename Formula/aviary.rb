# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.106'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.106/aviary_v1.0.106_darwin_arm64.tar.gz'
      sha256 'c3e57c32e890f4a97f5a557e66767579b5147d25e86560124f3c43b9d92f2f17'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.106/aviary_v1.0.106_darwin_amd64.tar.gz'
      sha256 'ec44e0946abbf01de73989a9a87e6c78c5b095e1d759a7df99f3edbe663844b8'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.106/aviary_v1.0.106_linux_arm64.tar.gz'
      sha256 '4a1e76d911c1c12085d816c4e918836e10b7700fc3d495bb940960c4397b5684'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.106/aviary_v1.0.106_linux_amd64.tar.gz'
      sha256 'bd97394bba4d6e50b723575a9f126226653f6ecd2a7bb2b3f2ea5c2f8b2a54f7'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
