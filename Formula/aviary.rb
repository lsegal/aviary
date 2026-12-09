# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.133'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.133/aviary_v1.0.133_darwin_arm64.tar.gz'
      sha256 '89171994e33c8351047a9f697265514e9c5c248b6e1737aafed58ee6ff187dd1'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.133/aviary_v1.0.133_darwin_amd64.tar.gz'
      sha256 '3ae8308f657f5ff634af24f93b15102751ad2c39e57fab51718e3ff500be944e'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.133/aviary_v1.0.133_linux_arm64.tar.gz'
      sha256 '037f3308599a3342d72abd7c9f6f612234b0bf5be58ae393029972b881dbed5f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.133/aviary_v1.0.133_linux_amd64.tar.gz'
      sha256 '469ac87a028c612d251e14ca7ab34b34120ef993985a1083462191f6aa77525a'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
