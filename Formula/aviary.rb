# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.102'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.102/aviary_v1.0.102_darwin_arm64.tar.gz'
      sha256 '629c802a3d44f8b19b5bc7164746fe9b66ae5feca26ac0e3bb0b9955644d8c6d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.102/aviary_v1.0.102_darwin_amd64.tar.gz'
      sha256 '6b4e1b3297df9d0a362c4548748605afacec8c218326d57d749a9638319a4690'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.102/aviary_v1.0.102_linux_arm64.tar.gz'
      sha256 'ca4598168083490f05210cf00319ce0ed79e4b464fe0e70af9e83fc61f55927d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.102/aviary_v1.0.102_linux_amd64.tar.gz'
      sha256 '9fe32b488930bc1a4909cad0c94c4637c4dfdb6dec7a9d5aa62a2d688cc650be'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
