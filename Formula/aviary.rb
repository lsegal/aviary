# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.326'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.326/aviary_v1.0.326_darwin_arm64.tar.gz'
      sha256 'e6147f2f698f511869a0f21d5cd463ada9150bf1c8ddf914e759cbcd3e01dc8e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.326/aviary_v1.0.326_darwin_amd64.tar.gz'
      sha256 'd995c42df0dc25c94053bc0990652f274f5e0cecfabe298b4bb4f5b3c2a8e622'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.326/aviary_v1.0.326_linux_arm64.tar.gz'
      sha256 'd5b4159255fa1bfd14bc4b29604faf7b3e16befd6feb2dc91df684d10b45d720'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.326/aviary_v1.0.326_linux_amd64.tar.gz'
      sha256 '8d3a8ba6b976eaddf7a7bd66645c9a522ecc03843026a6dc999082b070f0fb81'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
