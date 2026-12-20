# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.244'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.244/aviary_v1.0.244_darwin_arm64.tar.gz'
      sha256 '8e150dc7cca4e1aa94fb3f9362a6a89632be0f2823a6778199d58cbcda868887'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.244/aviary_v1.0.244_darwin_amd64.tar.gz'
      sha256 'de5e43b0b5c95affc65ea15632f83d89a6058658cd0160a6504ede0c6566bb45'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.244/aviary_v1.0.244_linux_arm64.tar.gz'
      sha256 '27b68327deb30f9b5d868e250ebe590d6de3b229d41fca1775fb53d6fdae9d3b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.244/aviary_v1.0.244_linux_amd64.tar.gz'
      sha256 'a0c1e683355b6258d369edfeefbbf0d1d06c86935e65acf91eec0eb80ad3c31a'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
