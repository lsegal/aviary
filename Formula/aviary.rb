# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.132'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.132/aviary_v1.0.132_darwin_arm64.tar.gz'
      sha256 '873e17271dfd64a348f03ca3b920fd9ccb65ab5d33d38940d719623858b0f2a0'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.132/aviary_v1.0.132_darwin_amd64.tar.gz'
      sha256 '7069b46071e59bf1265a8fc107f5f0de8cf238af52db7336293f9aa5bd433d4e'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.132/aviary_v1.0.132_linux_arm64.tar.gz'
      sha256 '3f1a7e2cdee5bbd2c6a66cfd6fbd0cc85dd75e9b8c0ca48cc27cd545cd896eac'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.132/aviary_v1.0.132_linux_amd64.tar.gz'
      sha256 '2268614c85cc25257e3be5635f3e798266d75aaca199ece0ae7ba85066dad06a'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
