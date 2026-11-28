# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.17'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.17/aviary_v1.0.17_darwin_arm64.tar.gz'
      sha256 '49f83776e7d29bc8e1773c4f2f2f5b49aa1082b33b573bd565723b1946dd00a1'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.17/aviary_v1.0.17_darwin_amd64.tar.gz'
      sha256 '6d8023cf98b8980202be8c0924dd1ad9cd3a68acfb060349537ca311a2f6e57d'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.17/aviary_v1.0.17_linux_arm64.tar.gz'
      sha256 '8b3e77f09678a065204e1bef067a00bea5cec84414e4641e8037aeb8ce95e27b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.17/aviary_v1.0.17_linux_amd64.tar.gz'
      sha256 'e968c96417d4fcbe72af3054226081f388b8d686648c9b41f17a4e181473ec17'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
