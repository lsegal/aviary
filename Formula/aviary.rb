# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.108'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.108/aviary_v1.0.108_darwin_arm64.tar.gz'
      sha256 'd6b6ab03fa3bb01071bf1241a995c5fcec61ee41bcad6c6026f1029195b77650'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.108/aviary_v1.0.108_darwin_amd64.tar.gz'
      sha256 '34788d39e8d08abe504e18b0fb3f39494e0070bd027da3d0932cd5ff0aff8660'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.108/aviary_v1.0.108_linux_arm64.tar.gz'
      sha256 'ea7ed1af937590c9428ad6117607588c7c659fd1758d67bd1a7c4112e520af13'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.108/aviary_v1.0.108_linux_amd64.tar.gz'
      sha256 '58157a04fb05acc47be0b2fd92c74e15560741858da29a73a44095e98b670e59'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
